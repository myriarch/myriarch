// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package updater

import (
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A connection that Winsock resets while the updater waits for the headers is retried.
func TestWinsockResetIsRetryable(t *testing.T) {
	for _, code := range []syscall.Errno{10053, 10054, 64} {
		err := &net.OpError{Op: "read", Err: os.NewSyscallError("wsarecv", code)}
		assert.True(t, retryableError(err), "errno %d", uint(code))
	}
	assert.False(t, retryableError(&net.OpError{Op: "read", Err: os.NewSyscallError("wsarecv", syscall.Errno(5))}))
}
