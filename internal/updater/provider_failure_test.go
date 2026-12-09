// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cutReader delivers part of the body and then fails like a reset connection.
type cutReader struct {
	data []byte
	err  error
}

func (c *cutReader) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		return 0, c.err
	}
	n := copy(p, c.data)
	c.data = c.data[n:]
	return n, nil
}

type providerEnv struct {
	*env
	p   *packagesProvider
	now time.Time
	url string
}

func newProviderEnv(t *testing.T, failedRetryBackoff time.Duration) *providerEnv {
	skipOnWindows(t)
	e := newEnv(t, "symlink")
	e.installOld("0.162.0")
	st, err := openStateStore(e.cfg.StateDir)
	require.NoError(t, err)
	pe := &providerEnv{env: e, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), url: "https://fleet.example.com/api/v1/artifacts/0.163.0/content/x.tar.gz"}
	offers := &offerBook{}
	offers.record(&protobufs.PackagesAvailable{Packages: map[string]*protobufs.PackageAvailable{
		"": {Version: "v0.163.0", File: &protobufs.DownloadableFile{DownloadUrl: pe.url}},
	}})
	pe.p = &packagesProvider{
		st: st, layout: e.layout, inst: e.inst, offers: offers,
		log: slog.New(slog.NewTextHandler(io.Discard, nil)), now: func() time.Time { return pe.now },
		backoff: failedRetryBackoff,
	}
	return pe
}

func TestCutDownloadBodyIsRetriedAfterOneMinute(t *testing.T) {
	pe := newProviderEnv(t, 10*time.Minute)
	archive := collectorArchive(t, "0.163.0")
	body := &cutReader{data: archive[:len(archive)/2], err: io.ErrUnexpectedEOF}
	err := pe.p.UpdateContent(context.Background(), "", pe.url, body, sha(archive), nil)
	require.Error(t, err)

	require.Error(t, pe.p.downloadGuard(sha(archive)), "refused right away")
	pe.now = pe.now.Add(59 * time.Second)
	err = pe.p.downloadGuard(sha(archive))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not retrying for another 1s")
	pe.now = pe.now.Add(2 * time.Second)
	assert.NoError(t, pe.p.downloadGuard(sha(archive)), "allowed after one minute")
}

func TestCutDownloadBodyKeepsAShorterConfiguredBackoff(t *testing.T) {
	pe := newProviderEnv(t, 15*time.Second)
	archive := collectorArchive(t, "0.163.0")
	body := &cutReader{data: archive[:10], err: errors.New("connection reset by peer")}
	require.Error(t, pe.p.UpdateContent(context.Background(), "", pe.url, body, sha(archive), nil))
	pe.now = pe.now.Add(14 * time.Second)
	require.Error(t, pe.p.downloadGuard(sha(archive)))
	pe.now = pe.now.Add(2 * time.Second)
	assert.NoError(t, pe.p.downloadGuard(sha(archive)))
}

func TestCutDownloadBodyWithGuardOffStaysOff(t *testing.T) {
	pe := newProviderEnv(t, 0)
	archive := collectorArchive(t, "0.163.0")
	body := &cutReader{data: archive[:10], err: io.ErrUnexpectedEOF}
	require.Error(t, pe.p.UpdateContent(context.Background(), "", pe.url, body, sha(archive), nil))
	assert.NoError(t, pe.p.downloadGuard(sha(archive)))
}

func TestBrokenPackageKeepsTheLongBackoff(t *testing.T) {
	pe := newProviderEnv(t, 10*time.Minute)
	archive := collectorArchive(t, "0.163.0")
	// the content hash that the offer names does not match the bytes
	wrong := sha([]byte("something else"))
	err := pe.p.UpdateContent(context.Background(), "", pe.url, strings.NewReader(string(archive)), wrong, nil)
	require.Error(t, err)
	pe.now = pe.now.Add(5 * time.Minute)
	require.Error(t, pe.p.downloadGuard(wrong), "still held after the short wait")
	pe.now = pe.now.Add(5*time.Minute + time.Second)
	assert.NoError(t, pe.p.downloadGuard(wrong))
}

func TestCancelledContextIsNotACutBody(t *testing.T) {
	pe := newProviderEnv(t, 10*time.Minute)
	archive := collectorArchive(t, "0.163.0")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Error(t, pe.p.UpdateContent(ctx, "", pe.url, strings.NewReader(string(archive)), sha(archive), nil))
	f, ok := pe.p.st.failure(sha(archive))
	require.True(t, ok)
	assert.Zero(t, f.Backoff)
}

func TestErrorBeforeTheBodyRecordsNothing(t *testing.T) {
	pe := newProviderEnv(t, 10*time.Minute)
	_, ok := pe.p.st.failure(sha([]byte("x")))
	assert.False(t, ok)
	assert.NoError(t, pe.p.downloadGuard(sha([]byte("x"))))
}

func TestFailureRecordFromOlderUpdaterReadsAsBefore(t *testing.T) {
	dir := t.TempDir()
	raw := `{"packages":{},"failures":{"` + strings.Repeat("ab", 32) + `":{"version":"0.163.0","error":"boom","at":"2026-12-01T12:00:00Z"}}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "packages.json"), []byte(raw), 0o600))
	st, err := openStateStore(dir)
	require.NoError(t, err)
	now := time.Date(2026, 12, 1, 12, 5, 0, 0, time.UTC)
	p := &packagesProvider{st: st, now: func() time.Time { return now }, backoff: 10 * time.Minute}
	hash := make([]byte, 32)
	for i := range hash {
		hash[i] = 0xab
	}
	f, ok := st.failure(hash)
	require.True(t, ok)
	assert.Zero(t, f.Backoff)
	err = p.downloadGuard(hash)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not retrying for another 5m0s")
}
