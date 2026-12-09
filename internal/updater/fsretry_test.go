// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var errTestLock = errors.New("simulated sharing violation")

// fakeRetry returns a retrier with a virtual clock: sleeping advances it.
func fakeRetry(isLock func(error) bool) (*fsRetry, *time.Duration, *int) {
	var clock time.Duration
	sleeps := 0
	base := time.Unix(1_700_000_000, 0)
	return &fsRetry{
		isLock: isLock,
		now:    func() time.Time { return base.Add(clock) },
		sleep:  func(d time.Duration) { clock += d; sleeps++ },
		first:  lockRetryFirstDelay,
		max:    lockRetryMaxDelay,
		budget: lockRetryBudget,
	}, &clock, &sleeps
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestFSRetrySucceedsWhenLockGoesAway(t *testing.T) {
	r, _, sleeps := fakeRetry(func(err error) bool { return errors.Is(err, errTestLock) })
	calls := 0
	err := r.do(quietLog(), "op", func() error {
		calls++
		if calls < 4 {
			return errTestLock
		}
		return nil
	})
	if err != nil {
		t.Fatalf("want success, got %v", err)
	}
	if calls != 4 || *sleeps != 3 {
		t.Fatalf("calls=%d sleeps=%d, want 4 and 3", calls, *sleeps)
	}
}

func TestFSRetryGivesUpAfterBudgetKeepingOriginalError(t *testing.T) {
	r, clock, _ := fakeRetry(func(err error) bool { return errors.Is(err, errTestLock) })
	calls := 0
	err := r.do(quietLog(), "rename x", func() error { calls++; return errTestLock })
	if err == nil || !errors.Is(err, errTestLock) {
		t.Fatalf("want wrapped lock error, got %v", err)
	}
	if !strings.Contains(err.Error(), "attempts") {
		t.Fatalf("error does not name the attempts: %v", err)
	}
	if calls < 5 || *clock > lockRetryBudget {
		t.Fatalf("calls=%d clock=%s: expected several attempts within the budget", calls, *clock)
	}
	if *clock < lockRetryBudget-2*lockRetryMaxDelay {
		t.Fatalf("gave up too early after %s", *clock)
	}
}

func TestFSRetryBackoffDoublesToCap(t *testing.T) {
	r, _, _ := fakeRetry(func(error) bool { return true })
	var delays []time.Duration
	var clock time.Duration
	base := time.Unix(1_700_000_000, 0)
	r.now = func() time.Time { return base.Add(clock) }
	r.sleep = func(d time.Duration) { delays = append(delays, d); clock += d }
	_ = r.do(quietLog(), "op", func() error { return errTestLock })
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, 1600 * time.Millisecond, 2 * time.Second, 2 * time.Second}
	if len(delays) < len(want) {
		t.Fatalf("delays %v", delays)
	}
	for i, w := range want {
		if delays[i] != w {
			t.Fatalf("delay %d = %s, want %s", i, delays[i], w)
		}
	}
}

func TestFSRetryNonLockErrorReturnsAtOnce(t *testing.T) {
	r, _, sleeps := fakeRetry(isTransientLockError)
	dir := t.TempDir()
	calls := 0
	err := r.do(quietLog(), "rename", func() error {
		calls++
		return os.Rename(filepath.Join(dir, "missing"), filepath.Join(dir, "dst"))
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
	if calls != 1 || *sleeps != 0 {
		t.Fatalf("calls=%d sleeps=%d, want one call and no sleep", calls, *sleeps)
	}
}

func TestIsTransientLockErrorOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Windows test checks the predicate per error code")
	}
	if isTransientLockError(os.ErrPermission) || isTransientLockError(errTestLock) {
		t.Fatal("the lock predicate must be false outside Windows")
	}
}

func TestFSRetryRenameAndRemoveAll(t *testing.T) {
	r, _, _ := fakeRetry(func(error) bool { return false })
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.MkdirAll(filepath.Join(a, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.rename(quietLog(), a, b); err != nil {
		t.Fatal(err)
	}
	if err := r.removeAll(quietLog(), b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(b); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("b still exists: %v", err)
	}
}

// Best-effort writes use noFSRetry: even an error that a retrier would treat
// as a lock is returned after one attempt, without a sleep.
func TestNoFSRetryRunsOnce(t *testing.T) {
	calls := 0
	lockErr := errors.New("locked")
	err := noFSRetry.do(nil, "op", func() error { calls++; return lockErr })
	if !errors.Is(err, lockErr) || err.Error() != lockErr.Error() {
		t.Fatalf("err = %v, want the original error unchanged", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

// The progress file goes through writeFileAtomicWith(noFSRetry, ...): it
// writes the file like writeFileAtomic.
func TestWriteFileAtomicWithNoRetryWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "attempt.json")
	if err := writeFileAtomicWith(noFSRetry, path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "{}" {
		t.Fatalf("read %q, %v", got, err)
	}
}
