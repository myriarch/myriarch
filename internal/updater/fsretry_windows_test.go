// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestIsTransientLockErrorCodesOnWindows(t *testing.T) {
	cases := []struct {
		err  syscall.Errno
		want bool
	}{
		{windows.ERROR_ACCESS_DENIED, true},
		{windows.ERROR_SHARING_VIOLATION, true},
		{windows.ERROR_LOCK_VIOLATION, true},
		{windows.ERROR_FILE_NOT_FOUND, false},
		{windows.ERROR_PATH_NOT_FOUND, false},
		{windows.ERROR_DIR_NOT_EMPTY, false},
		{windows.ERROR_ALREADY_EXISTS, false},
	}
	for _, c := range cases {
		wrapped := []error{
			c.err,
			&os.LinkError{Op: "rename", Old: "a", New: "b", Err: c.err},
			&os.PathError{Op: "remove", Path: "a", Err: c.err},
			fmt.Errorf("wrap: %w", c.err),
		}
		for _, e := range wrapped {
			if got := isTransientLockError(e); got != c.want {
				t.Errorf("isTransientLockError(%T %v) = %v, want %v", e, c.err, got, c.want)
			}
		}
	}
}

// A file that is open without FILE_SHARE_DELETE blocks the removal of its
// directory. The retry must wait it out and then remove the directory.
func TestFSRetryRemoveAllWaitsForOpenFileOnWindows(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "0.1.0.tmp-x")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "otelcol-contrib.exe")
	if err := os.WriteFile(file, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.CloseHandle(h)
	}()
	if err := defaultFSRetry.removeAll(nil, dir); err != nil {
		t.Fatalf("removeAll after release: %v", err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory still exists: %v", err)
	}
}

// A file that is open without FILE_SHARE_DELETE blocks the rename of its
// directory, as an antivirus scan does. The retry must wait it out.
func TestFSRetryRenameWaitsForOpenFileOnWindows(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "0.1.0.tmp-x")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "otelcol-contrib.exe")
	if err := os.WriteFile(file, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "0.1.0")
	if err := os.Rename(src, dst); err == nil {
		_ = syscall.CloseHandle(h)
		t.Skip("the platform allowed the rename while the file was open; nothing to retry")
	} else if !isTransientLockError(err) {
		_ = syscall.CloseHandle(h)
		t.Fatalf("unexpected error %v", err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.CloseHandle(h)
	}()
	if err := defaultFSRetry.rename(nil, src, dst); err != nil {
		t.Fatalf("rename after release: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "otelcol-contrib.exe")); err != nil {
		t.Fatal(err)
	}
}
