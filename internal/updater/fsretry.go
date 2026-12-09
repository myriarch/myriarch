// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"fmt"
	"log/slog"
	"os"
	"time"
)

// On Windows a directory cannot be renamed or removed while another process
// holds a file in it open without FILE_SHARE_DELETE. Real-time antivirus does
// that for a few seconds after a new executable was written or started, and
// Windows can still hold an executable for a moment after the program that ran
// from it has exited (the preflight runs the new collector from the staging
// directory; Go's own tools retry for the same reason). So the moves and
// removals in the version tree fail transiently with ERROR_ACCESS_DENIED,
// ERROR_SHARING_VIOLATION or ERROR_LOCK_VIOLATION.
// fsRetry retries such operations with a short backoff; on other systems the
// predicate is always false and every operation runs exactly once.

const (
	lockRetryFirstDelay = 100 * time.Millisecond
	lockRetryMaxDelay   = 2 * time.Second
	lockRetryBudget     = 60 * time.Second
)

// fsRetry runs file system operations and retries transient lock errors.
// The clock, the sleep and the predicate are fields so tests can replace them.
type fsRetry struct {
	isLock func(error) bool
	now    func() time.Time
	sleep  func(time.Duration)
	first  time.Duration
	max    time.Duration
	budget time.Duration
}

// defaultFSRetry is used by the install path.
var defaultFSRetry = &fsRetry{
	isLock: isTransientLockError,
	now:    time.Now,
	sleep:  time.Sleep,
	first:  lockRetryFirstDelay,
	max:    lockRetryMaxDelay,
	budget: lockRetryBudget,
}

// noFSRetry runs every operation once. Best-effort writes use it, so a held
// file never stalls their caller.
var noFSRetry = &fsRetry{
	isLock: func(error) bool { return false },
	now:    time.Now,
	sleep:  time.Sleep,
}

// do runs fn until it succeeds, fails with an error that is not a transient
// lock, or the time budget is spent. After the budget the last error is
// returned wrapped with the attempt count and the time spent (errors.Is and
// errors.As still see the original error). A warning names the attempts when
// a retry was needed.
func (r *fsRetry) do(log *slog.Logger, what string, fn func() error) error {
	if log == nil {
		log = slog.Default()
	}
	start := r.now()
	delay := r.first
	for attempt := 1; ; attempt++ {
		err := fn()
		if err == nil {
			if attempt > 1 {
				log.Warn("file operation needed retries because a file was locked (antivirus scan?)",
					"op", what, "attempts", attempt, "elapsed", r.now().Sub(start).Round(time.Millisecond))
			}
			return nil
		}
		if !r.isLock(err) {
			return err
		}
		elapsed := r.now().Sub(start)
		if elapsed+delay > r.budget {
			log.Warn("file operation still locked, giving up",
				"op", what, "attempts", attempt, "elapsed", elapsed.Round(time.Millisecond), "err", err)
			return fmt.Errorf("%s: still locked after %d attempts in %s: %w", what, attempt, elapsed.Round(time.Millisecond), err)
		}
		r.sleep(delay)
		delay *= 2
		if delay > r.max {
			delay = r.max
		}
	}
}

// rename is os.Rename with retries on transient locks.
func (r *fsRetry) rename(log *slog.Logger, oldPath, newPath string) error {
	return r.do(log, "rename "+oldPath, func() error { return os.Rename(oldPath, newPath) })
}

// removeAll is os.RemoveAll with retries on transient locks.
func (r *fsRetry) removeAll(log *slog.Logger, path string) error {
	return r.do(log, "remove "+path, func() error { return os.RemoveAll(path) })
}
