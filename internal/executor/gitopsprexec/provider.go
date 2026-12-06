// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package gitopsprexec

import (
	"context"
	"net/url"
	"strings"

	"github.com/myriarch/myriarch/internal/domain"
)

// remoteRequest is a pull or merge request as the provider reports it.
type remoteRequest struct {
	ID          string // number (GitHub) or iid (GitLab)
	Ref         string // github-pr:<owner>/<repo>#<n> or gitlab-mr:<project>!<iid>
	URL         string
	Head        string // source branch
	State       domain.ChangeRequestState
	MergeCommit string
}

// provider is the part of a Git hosting API that the executor needs.
type provider interface {
	// headSHA returns the commit at the head of a branch.
	headSHA(ctx context.Context, branch string) (sha string, exists bool, err error)
	// readFile reads a file at a ref (branch); at most 1 MiB.
	readFile(ctx context.Context, ref, path string) (content []byte, found bool, err error)
	// commit writes files in one commit onto branch. A missing branch is
	// created from createFrom (a branch name); otherwise the commit goes on
	// the head of the branch.
	commit(ctx context.Context, branch, base, createFrom, msg string, files map[string][]byte) (sha string, err error)
	// findRequest returns the latest request with this head branch, in any state.
	findRequest(ctx context.Context, head string) (*remoteRequest, error)
	openRequest(ctx context.Context, head, base, title, body string, labels, reviewers []string) (*remoteRequest, error)
	getRequest(ctx context.Context, id string) (*remoteRequest, error)
	closeRequest(ctx context.Context, id, comment string) error
	deleteBranch(ctx context.Context, branch string) error
}

// safeRequestURL returns raw if it is a URL with the scheme of the API URL on
// the API host or on the web host of the provider, and an empty string
// otherwise. The URL comes from an API answer and is shown to operators as a
// link, so it must not lead anywhere else than the configured server. The web
// host is the host of the API URL without a leading "api." (github.com for
// api.github.com). Hosts are compared case-insensitively and an explicit
// default port (80 for http, 443 for https) equals no port.
func safeRequestURL(raw, apiBase string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Host == "" {
		return ""
	}
	b, err := url.Parse(apiBase)
	if err != nil || u.Scheme != b.Scheme {
		return ""
	}
	host, port := hostPort(u)
	apiHost, apiPort := hostPort(b)
	if port == apiPort && (host == apiHost || host == strings.TrimPrefix(apiHost, "api.")) {
		return u.String()
	}
	return ""
}

// hostPort returns the lower-case host name and the port of u, with the
// default port of the scheme filled in.
func hostPort(u *url.URL) (host, port string) {
	port = u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return strings.ToLower(u.Hostname()), port
}
