// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package updater

import (
	"errors"
	"syscall"
)

// Winsock reports a reset or aborted connection with its own error codes, not with the errno values that syscall.ECONNRESET and
// syscall.ECONNABORTED stand for on Windows.
const (
	wsaeConnAborted syscall.Errno = 10053
	wsaeConnReset   syscall.Errno = 10054
	// errorNetnameDeleted is ERROR_NETNAME_DELETED, the code of a connection that the peer closed during an overlapped read.
	errorNetnameDeleted syscall.Errno = 64
)

// isWinsockReset reports whether err is a reset or aborted connection in the codes of Winsock.
func isWinsockReset(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == wsaeConnAborted || errno == wsaeConnReset || errno == errorNetnameDeleted
}
