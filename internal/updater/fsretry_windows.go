// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package updater

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// isTransientLockError reports whether err is a sharing or lock error that
// another process (for example an antivirus scan) causes for a short time.
func isTransientLockError(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
