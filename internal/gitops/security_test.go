// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package gitops

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/eventbus"
)

const minimalBlueprint = hdr + "kind: Blueprint\nmetadata:\n  name: base\nspec:\n  config:\n    receivers: {}\n"

// GIT-5: symbolic links and special files are never followed.
func TestParseReportsSymlinksAndSpecialFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"blueprints/base.yaml":     &fstest.MapFile{Data: []byte(minimalBlueprint)},
		"blueprints/escape.yaml":   &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../../../etc/passwd")},
		"blueprints/pipe.yaml":     &fstest.MapFile{Mode: fs.ModeNamedPipe},
		"samples/agents/link.yaml": &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("/etc/passwd")},
	}
	pr := ParseDetailed(fsys, ".", "c")
	var bad []string
	for _, is := range pr.Issues {
		if is.Code == "not_regular_file" {
			bad = append(bad, is.File)
		}
	}
	assert.ElementsMatch(t, []string{"blueprints/escape.yaml", "blueprints/pipe.yaml"}, bad)
	assert.Len(t, pr.Snapshot.Blueprints, 1, "regular files are still parsed")

	_, issues := ParseSamples(fsys, ".")
	require.Len(t, issues, 1)
	assert.Equal(t, "not_regular_file", issues[0].Code)
	assert.Equal(t, "samples/agents/link.yaml", issues[0].File)
}

// The checked-out directory is opened as a root: a symbolic link to a file outside the repository is neither read
// nor does it make the revision valid.
func TestSyncRefusesSymlinkToFileOutsideTheRepository(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	require.NoError(t, os.WriteFile(outside, []byte(hdr+"kind: Blueprint\nmetadata:\n  name: smuggled\nspec:\n  config:\n    receivers: {}\n"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(f.dir, "blueprints", "smuggled.yaml")))
	s := f.build(t)
	require.NoError(t, s.SyncNow(context.Background(), "poll"))

	st := f.status(t)
	assert.Equal(t, "error", st.State, "a repository with a symbolic link is invalid")
	found := false
	for _, is := range st.Issues {
		if is.Code == "not_regular_file" && strings.HasSuffix(is.File, "smuggled.yaml") {
			found = true
		}
	}
	assert.True(t, found, "%+v", st.Issues)
	snap, _ := f.st.GitOps().GetSnapshot(context.Background())
	for _, b := range snap.Blueprints {
		assert.NotEqual(t, "smuggled", b.Name, "the outside file must not be parsed")
	}
	// the root based file system also refuses direct reads through the link
	rootFS, err := os.OpenRoot(f.dir)
	require.NoError(t, err)
	defer rootFS.Close()
	_, err = fs.ReadFile(rootFS.FS(), "blueprints/smuggled.yaml")
	assert.Error(t, err, "os.Root must not follow a link out of the repository")
}

// GIT-2: sizes are checked before reading, counts and totals are bounded.
func TestParseLimits(t *testing.T) {
	big := hdr + "kind: Blueprint\nmetadata:\n  name: big\nspec:\n  config:\n    receivers:\n      x: " + strings.Repeat("a", 2048) + "\n"
	fsys := fstest.MapFS{
		"blueprints/base.yaml": &fstest.MapFile{Data: []byte(minimalBlueprint)},
		"blueprints/big.yaml":  &fstest.MapFile{Data: []byte(big)},
	}
	pr := ParseDetailedLimited(fsys, ".", "c", Limits{MaxFileBytes: 1024})
	assert.Contains(t, codes(pr.Issues), "file_too_large")
	assert.Len(t, pr.Snapshot.Blueprints, 1, "the large file is skipped")

	many := fstest.MapFS{}
	for i := 0; i < 10; i++ {
		many[fmt.Sprintf("blueprints/b%d.yaml", i)] = &fstest.MapFile{Data: []byte(strings.Replace(minimalBlueprint, "name: base", fmt.Sprintf("name: b%d", i), 1))}
	}
	pr = ParseDetailedLimited(many, ".", "c", Limits{MaxFiles: 4})
	assert.Equal(t, 1, countCode(pr.Issues, "too_many_files"), "reported once")
	assert.Len(t, pr.Snapshot.Blueprints, 4)

	pr = ParseDetailedLimited(many, ".", "c", Limits{MaxTotalBytes: 3 * int64(len(minimalBlueprint))})
	assert.Contains(t, codes(pr.Issues), "repository_too_large")

	// a file that grows after the size check is still read with a hard cap
	b, err := readLimited(fstest.MapFS{"x.yaml": &fstest.MapFile{Data: bytes.Repeat([]byte("a"), 100)}}, "x.yaml", 10)
	assert.Error(t, err)
	assert.Nil(t, b)

	// time budget
	pr = ParseDetailedLimited(many, ".", "c", Limits{Deadline: time.Now().Add(-time.Second)})
	assert.Contains(t, codes(pr.Issues), "time_budget_exceeded")

	// samples
	samples := fstest.MapFS{"samples/agents/big.yaml": &fstest.MapFile{Data: []byte(strings.Repeat("a", 4096))}}
	_, issues := ParseSamplesLimited(samples, ".", Limits{MaxFileBytes: 1024})
	assert.Contains(t, codes(issues), "file_too_large")
}

func TestStrictCheckBudgetIsReported(t *testing.T) {
	old := maxNodeVisit
	maxNodeVisit = 5
	defer func() { maxNodeVisit = old }()
	fsys := osDirFS(t, "../testdata/gitops")
	pr := ParseDetailed(fsys, ".", "c")
	assert.Contains(t, codes(pr.Issues), "repository_too_complex", "an exhausted budget must not silently disable the strict checks")
}

func countCode(is domain.Issues, code string) int {
	n := 0
	for _, i := range is {
		if i.Code == code {
			n++
		}
	}
	return n
}

// The sync cycle applies the configured limits.
func TestSyncAppliesConfiguredLimits(t *testing.T) {
	f := newFixture(t)
	f.cfg.MaxFiles = 3
	s := f.build(t)
	require.NoError(t, s.SyncNow(context.Background(), "poll"))
	st := f.status(t)
	assert.Equal(t, "error", st.State)
	found := false
	for _, is := range st.Issues {
		found = found || is.Code == "too_many_files"
	}
	assert.True(t, found)
}

// IN-1: delivery ids are processed once, the endpoint is rate limited and every call is audited.
func TestWebhookReplayRateLimitAndAudit(t *testing.T) {
	f := newFixture(t)
	f.cfg.RepoURL = hookRepoURL
	s := f.build(t)
	events, cancel := f.bus.Subscribe(eventbus.GitOpsSyncRequested)
	defer cancel()
	count := func() int {
		n := 0
		for {
			select {
			case <-events:
				n++
			case <-time.After(150 * time.Millisecond):
				return n
			}
		}
	}
	send := func(delivery string) *httptest.ResponseRecorder {
		return webhookRequest(t, s, func(r *http.Request, b []byte) {
			r.Header.Set("X-Gitlab-Token", "s3cret")
			if delivery != "" {
				r.Header.Set("X-Gitlab-Event-UUID", delivery)
			}
		})
	}
	assert.Equal(t, http.StatusAccepted, send("d-1").Code)
	assert.Equal(t, 1, count())
	// the same delivery (provider retry or captured request) is acknowledged without a second sync
	w := send("d-1")
	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.Contains(t, w.Body.String(), "duplicate")
	assert.Equal(t, 0, count())
	assert.Equal(t, http.StatusAccepted, send("d-2").Code)
	assert.Equal(t, 1, count())

	// rejected calls are audited
	w = webhookRequest(t, s, func(r *http.Request, b []byte) { r.Header.Set("X-Gitlab-Token", "wrong") })
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	actions := map[string]int{}
	results := map[string]int{}
	for _, e := range f.st.AuditEvents() {
		if e.Action == "gitops.webhook" {
			actions[fmt.Sprint(e.Details["outcome"])]++
			results[e.Result]++
		}
	}
	assert.Equal(t, 2, actions["accepted"])
	assert.Equal(t, 1, actions["duplicate"])
	assert.Equal(t, 1, actions["rejected"])
	assert.Equal(t, 1, results["failure"])

	// burst limit per replica
	limited := 0
	for i := 0; i < 30; i++ {
		if send(fmt.Sprintf("flood-%d", i)).Code == http.StatusTooManyRequests {
			limited++
		}
	}
	assert.Greater(t, limited, 10, "the webhook must be rate limited")
	last := send("flood-last")
	if last.Code == http.StatusTooManyRequests {
		assert.NotEmpty(t, last.Header().Get("Retry-After"))
	}
}

// Only push events of the configured repository and branch request a sync; everything else is
// acknowledged or refused and audited.
func TestWebhookAcceptsOnlyPushesOfTheConfiguredRepositoryAndBranch(t *testing.T) {
	f := newFixture(t)
	f.cfg.RepoURL = "https://git.example.com/ops/fleet-config.git"
	f.cfg.WebhookSecret = "s3cret"
	s := f.build(t)
	s.hookLimiter = rate.NewLimiter(rate.Inf, 1) // the rate limit has its own test
	events, cancel := f.bus.Subscribe(eventbus.GitOpsSyncRequested)
	defer cancel()

	sign := func(body string) string {
		m := hmac.New(sha256.New, []byte("s3cret"))
		m.Write([]byte(body))
		return "sha256=" + hex.EncodeToString(m.Sum(nil))
	}
	github := func(event, contentType, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/gitops/webhook", strings.NewReader(body))
		r.Header.Set("X-Hub-Signature-256", sign(body))
		r.Header.Set("X-GitHub-Event", event)
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		w := httptest.NewRecorder()
		s.WebhookHandler().Handler(w, r)
		return w
	}
	gitlab := func(event, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/gitops/webhook", strings.NewReader(body))
		r.Header.Set("X-Gitlab-Token", "s3cret")
		r.Header.Set("X-Gitlab-Event", event)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.WebhookHandler().Handler(w, r)
		return w
	}
	push := func(ref, repo string) string {
		return fmt.Sprintf(`{"ref":%q,"repository":{"clone_url":%q,"html_url":"https://git.example.com/other/thing"}}`, ref, repo)
	}
	synced := func() int {
		n := len(events)
		for i := 0; i < n; i++ {
			<-events
		}
		return n
	}
	const ok = "https://git.example.com/ops/fleet-config.git"

	// accepted: JSON and the default form encoding of GitHub (the JSON is in the field payload)
	body := push("refs/heads/main", ok)
	assert.Equal(t, http.StatusAccepted, github("push", "application/json", body).Code)
	assert.Equal(t, 1, synced())
	form := "payload=" + url.QueryEscape(body)
	assert.Equal(t, http.StatusAccepted, github("push", "application/x-www-form-urlencoded", form).Code)
	assert.Equal(t, 1, synced(), "a form-encoded GitHub push requests a sync")
	assert.Equal(t, http.StatusAccepted, github("push", "application/json; charset=utf-8", push("refs/heads/main", "git@git.example.com:ops/fleet-config.git")).Code)
	assert.Equal(t, 1, synced(), "the ssh URL of the same repository matches")
	assert.Equal(t, http.StatusAccepted, gitlab("Push Hook", `{"ref":"refs/heads/main","project":{"web_url":"https://git.example.com/ops/fleet-config"}}`).Code)
	assert.Equal(t, 1, synced())

	// ignored with 202 and no sync
	ignored := map[string]*httptest.ResponseRecorder{
		"event":                github("issues", "application/json", body),
		"gitlab tag push hook": gitlab("Tag Push Hook", body),
		"repository":           github("push", "application/json", push("refs/heads/main", "https://git.example.com/ops/other.git")),
		"branch":               github("push", "application/json", push("refs/heads/feature", ok)),
		"tag ref":              github("push", "application/json", push("refs/tags/main", ok)),
		"no repository":        github("push", "application/json", `{"ref":"refs/heads/main"}`),
		"homepage only": github("push", "application/json",
			`{"ref":"refs/heads/main","repository":{"clone_url":"https://git.example.com/ops/other.git","homepage":"https://git.example.com/ops/fleet-config"}}`),
	}
	for note, w := range ignored {
		assert.Equal(t, http.StatusAccepted, w.Code, note)
		assert.Contains(t, w.Body.String(), "ignored", note)
	}
	assert.Equal(t, 0, synced())

	// a ping is acknowledged and audited, without a sync
	w := github("ping", "application/json", `{"zen":"keep it logically awesome"}`)
	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.Equal(t, 0, synced())

	// refused: another content type, a body that is no JSON, a form without payload
	for name, w := range map[string]*httptest.ResponseRecorder{
		"text":       github("push", "text/plain", body),
		"no type":    github("push", "", body),
		"xml":        github("push", "application/xml", "<push/>"),
		"not JSON":   github("push", "application/json", "{"),
		"empty form": github("push", "application/x-www-form-urlencoded", "other=1"),
	} {
		assert.GreaterOrEqual(t, w.Code, 400, name)
		assert.Less(t, w.Code, 500, name)
	}
	assert.Equal(t, http.StatusUnsupportedMediaType, github("push", "text/plain", body).Code)
	assert.Equal(t, http.StatusBadRequest, github("push", "application/json", "{").Code)
	assert.Equal(t, 0, synced())

	// the secret is checked first: a wrong one answers 401 whatever the content type
	r := httptest.NewRequest(http.MethodPost, "/api/v1/gitops/webhook", strings.NewReader(body))
	r.Header.Set("X-Gitlab-Token", "wrong")
	r.Header.Set("Content-Type", "text/plain")
	w = httptest.NewRecorder()
	s.WebhookHandler().Handler(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var got []string
	for _, e := range f.st.AuditEvents() {
		if e.Action == "gitops.webhook" {
			got = append(got, fmt.Sprint(e.Details["outcome"], "/", e.Details["note"]))
		}
	}
	count := map[string]int{}
	for _, g := range got {
		count[g]++
	}
	assert.Equal(t, 4, count["accepted/<nil>"])
	assert.Equal(t, 2, count["ignored/event"])
	assert.Equal(t, 3, count["ignored/repository"])
	assert.Equal(t, 2, count["ignored/branch"])
	assert.Equal(t, 1, count["ping/<nil>"], "a ping is audited")
	assert.Equal(t, 8, count["rejected/<nil>"], "refused deliveries and the wrong secret are audited")
}

func TestRepoKey(t *testing.T) {
	for raw, want := range map[string]string{
		"https://git.example.com/ops/fleet-config.git":     "git.example.com/ops/fleet-config",
		"https://user:tok@Git.Example.com:8443/Ops/Fleet/": "git.example.com/ops/fleet",
		"ssh://git@git.example.com:2222/ops/fleet-config":  "git.example.com/ops/fleet-config",
		"git@git.example.com:ops/fleet-config.git":         "git.example.com/ops/fleet-config",
		"dir:/srv/fleet":           "",
		"file:///srv/fleet.git":    "",
		"":                         "",
		"https://git.example.com/": "",
	} {
		assert.Equal(t, want, repoKey(raw), raw)
	}
}
