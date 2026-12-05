// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package gitops

import (
	"context"
	"crypto/x509"
	"errors"
	"net"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/myriarch/myriarch/internal/netguard"
)

// Reasons of a failed fetch (Issue.Reason of the issue sync_failed). Every
// value has a next step in docs/operations/troubleshooting.md.
const (
	reasonAuthFailed     = "auth_failed"
	reasonAccessDenied   = "access_denied"
	reasonOutboundDenied = "outbound_denied"
	reasonUnknownCA      = "unknown_ca"
	reasonTimeout        = "timeout"
	reasonBranchNotFound = "branch_not_found"
	reasonRepoTooLarge   = "repo_too_large"
)

// errRepoTooLarge marks a repository that exceeds gitops.maxRepoBytes.
var errRepoTooLarge = errors.New("the repository exceeds gitops.maxRepoBytes")

// classifyFetchError names the reason of a failed fetch, or "" if the error
// is not one of the known classes. It looks at error types, never at message
// text.
func classifyFetchError(err error) string {
	var unknownCA x509.UnknownAuthorityError
	var netErr net.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errRepoTooLarge), errors.Is(err, errResponseTooLarge):
		return reasonRepoTooLarge
	case errors.Is(err, netguard.ErrDenied):
		return reasonOutboundDenied
	case errors.As(err, &unknownCA):
		return reasonUnknownCA
	case errors.Is(err, transport.ErrAuthenticationRequired):
		return reasonAuthFailed
	case errors.Is(err, transport.ErrAuthorizationFailed), errors.Is(err, transport.ErrRepositoryNotFound):
		return reasonAccessDenied
	case errors.Is(err, plumbing.ErrReferenceNotFound), errors.As(err, new(git.NoMatchingRefSpecError)):
		return reasonBranchNotFound
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return reasonTimeout
	}
	return ""
}
