// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package gitops

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/netguard"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

var _ net.Error = timeoutErr{}

// Errors that cannot be provoked by the Git server fixture are classified from wrapped errors.
func TestClassifyFetchErrorWrapped(t *testing.T) {
	wrap := func(err error) error { return fmt.Errorf("git fetch https://git.example.com/x: %w", err) }
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"outbound policy", wrap(fmt.Errorf("dial: %w: 10.0.0.1", netguard.ErrDenied)), reasonOutboundDenied},
		{"deadline", wrap(context.DeadlineExceeded), reasonTimeout},
		{"network timeout", wrap(timeoutErr{}), reasonTimeout},
		{"repository size", wrap(fmt.Errorf("%w (10 bytes)", errRepoTooLarge)), reasonRepoTooLarge},
		{"response size", wrap(errResponseTooLarge), reasonRepoTooLarge},
		{"unknown authority", wrap(x509.UnknownAuthorityError{}), reasonUnknownCA},
		{"authentication", wrap(transport.ErrAuthenticationRequired), reasonAuthFailed},
		{"authorization", wrap(transport.ErrAuthorizationFailed), reasonAccessDenied},
		{"repository not found", wrap(transport.ErrRepositoryNotFound), reasonAccessDenied},
		{"reference", wrap(plumbing.ErrReferenceNotFound), reasonBranchNotFound},
		{"refspec", wrap(git.NoMatchingRefSpecError{}), reasonBranchNotFound},
		{"unclassified", errors.New("authentication failed for a reason in the message text"), ""},
		{"nil", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assert.Equal(t, c.want, classifyFetchError(c.err)) })
	}
}

// tlsGitServer serves a bare copy of the example repository over HTTPS with the
// token "tok-123". Requests below /deny/ are answered with 403.
func tlsGitServer(t *testing.T) (baseURL, caFile, tokenFile string) {
	t.Helper()
	requireGit(t)
	work := workRepo(t, "")
	bareRoot := t.TempDir()
	runGit(t, bareRoot, "clone", "-q", "--bare", work, "repo.git")
	backend := filepath.Join(runGit(t, bareRoot, "--exec-path"), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skip("git-http-backend not available")
	}
	cgiHandler := &cgi.Handler{
		Path: backend,
		Env:  []string{"GIT_PROJECT_ROOT=" + bareRoot, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"},
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, p, ok := r.BasicAuth(); !ok || p != "tok-123" {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/deny/") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		cgiHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	caFile = filepath.Join(dir, "ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600))
	tokenFile = filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("tok-123\n"), 0o600))
	return srv.URL, caFile, tokenFile
}

// The classes depend on the error types that go-git returns for real answers of a server.
func TestClassifyFetchError(t *testing.T) {
	base, caFile, tokenFile := tlsGitServer(t)
	wrongToken := filepath.Join(t.TempDir(), "wrong")
	require.NoError(t, os.WriteFile(wrongToken, []byte("wrong\n"), 0o600))

	cases := []struct {
		name   string
		path   string
		branch string
		auth   config.GitAuthConfig
		reason string
	}{
		{"wrong token (401)", "/repo.git", "", config.GitAuthConfig{TokenFile: wrongToken, CAFile: caFile}, reasonAuthFailed},
		{"no access (403)", "/deny/repo.git", "", config.GitAuthConfig{TokenFile: tokenFile, CAFile: caFile}, reasonAccessDenied},
		{"wrong URL (404)", "/missing.git", "", config.GitAuthConfig{TokenFile: tokenFile, CAFile: caFile}, reasonAccessDenied},
		{"unknown branch", "/repo.git", "nonexistent", config.GitAuthConfig{TokenFile: tokenFile, CAFile: caFile}, reasonBranchNotFound},
		{"unknown certificate authority", "/repo.git", "", config.GitAuthConfig{TokenFile: tokenFile}, reasonUnknownCA},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := gitFixture(t, base+c.path, "")
			f.cfg.Auth = c.auth
			if c.branch != "" {
				f.cfg.Branch = c.branch
			}
			require.Error(t, f.build(t).SyncNow(context.Background(), "poll"))
			st := f.status(t)
			require.Len(t, st.Issues, 1)
			assert.Equal(t, "sync_failed", st.Issues[0].Code)
			assert.Equal(t, c.reason, st.Issues[0].Reason)
			syncs, _, err := f.st.GitOps().ListSyncs(context.Background(), 10, 0)
			require.NoError(t, err)
			require.NotEmpty(t, syncs)
			assert.Equal(t, c.reason, syncs[0].Issues[0].Reason, "the history carries the reason, too")
		})
	}

	t.Run("a working repository has no issue", func(t *testing.T) {
		f := gitFixture(t, base+"/repo.git", "")
		f.cfg.Auth = config.GitAuthConfig{TokenFile: tokenFile, CAFile: caFile}
		require.NoError(t, f.build(t).SyncNow(context.Background(), "poll"))
		assert.Equal(t, "ok", f.status(t).State)
	})

	t.Run("a path that is not in the revision", func(t *testing.T) {
		f := gitFixture(t, base+"/repo.git", "no/such/dir")
		f.cfg.Auth = config.GitAuthConfig{TokenFile: tokenFile, CAFile: caFile}
		require.NoError(t, f.build(t).SyncNow(context.Background(), "poll"))
		st := f.status(t)
		assert.Equal(t, "error", st.State)
		require.Len(t, st.Issues, 1)
		assert.Equal(t, "path_not_found", st.Issues[0].Code)
		assert.Contains(t, st.Issues[0].Message, "no/such/dir")
	})
}

// A destination that the outbound policy refuses is classified through the real dial error.
func TestClassifyOutboundDenied(t *testing.T) {
	base, _, tokenFile := tlsGitServer(t)
	t.Cleanup(func() { // the protocols are process wide: restore go-git's defaults
		installMu.Lock()
		defer installMu.Unlock()
		client.InstallProtocol("https", githttp.DefaultClient)
		client.InstallProtocol("http", githttp.DefaultClient)
	})
	policy, err := netguard.New(nil)
	require.NoError(t, err)
	f := gitFixture(t, base+"/repo.git", "")
	f.policy, f.httpClient = policy, policy.Client(time.Minute)
	f.cfg.Auth = config.GitAuthConfig{TokenFile: tokenFile}
	require.Error(t, f.build(t).SyncNow(context.Background(), "poll"))
	assert.Equal(t, reasonOutboundDenied, f.status(t).Issues[0].Reason)
}

func TestMissingPathIsPathNotFound(t *testing.T) {
	f := newFixture(t)
	f.cfg.Path = "nope"
	s := f.build(t)
	require.NoError(t, s.SyncNow(context.Background(), "poll"))
	st := f.status(t)
	assert.Equal(t, "error", st.State)
	require.Len(t, st.Issues, 1)
	assert.Equal(t, "path_not_found", st.Issues[0].Code)
	assert.Empty(t, st.Issues[0].Reason)
}

// The token reaches neither the status, nor the history, nor the log, nor the audit records.
func TestFetchErrorNeverContainsToken(t *testing.T) {
	base, caFile, _ := tlsGitServer(t)
	const secret = "s3cr3t-token-value-0042"
	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(secret+"\n"), 0o600))

	f := gitFixture(t, base+"/repo.git", "")
	f.cfg.Auth = config.GitAuthConfig{Username: "ci-bot", TokenFile: tokenFile, CAFile: caFile}
	s := f.build(t) // the server accepts another token and answers 401
	var logs bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ctx := context.Background()
	require.Error(t, s.SyncNow(ctx, "poll"))
	s.syncSafe(ctx, "poll", "")
	for i := 0; i < 4; i++ { // the fifth consecutive failure sends the notification
		s.syncSafe(ctx, "poll", "")
	}

	st, err := f.st.GitOps().GetStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, reasonAuthFailed, st.Issues[0].Reason)
	syncs, _, err := f.st.GitOps().ListSyncs(ctx, 50, 0)
	require.NoError(t, err)
	require.NotEmpty(t, syncs)
	all := fmt.Sprintf("%+v", st) + fmt.Sprintf("%+v", syncs) + logs.String() + fmt.Sprintf("%+v", f.st.AuditEvents())
	assert.NotContains(t, all, secret)
	assert.NotContains(t, logs.String(), "tok-123")
	assert.Contains(t, logs.String(), "gitops sync failed", "the log has the failure, without the token")
	sent := f.notifier.all()
	require.NotEmpty(t, sent, "the fifth consecutive failure sends a notification")
	assert.NotContains(t, fmt.Sprintf("%+v", sent), secret)
}
