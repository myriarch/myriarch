// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package artifact

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/store"
)

func edgeFleet(version string) domain.Fleet {
	return domain.Fleet{ObjectMeta: domain.ObjectMeta{Name: "edge"}, FleetSpec: domain.FleetSpec{
		Collector: domain.CollectorSpec{Version: version}, Update: domain.UpdateSpec{Executor: domain.ExecutorUpdater}}}
}

// replica2 is a second cache on the store of f with its own directory.
func (f *fixture) replica2() *Cache {
	cfg := f.cfg
	cfg.Dir = f.t.TempDir()
	d := f.deps
	d.Registerer = nil
	c, err := NewCache(cfg, d)
	require.NoError(f.t, err)
	f.t.Cleanup(func() {
		wctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		assert.NoError(f.t, c.WaitPrepared(wctx))
	})
	return c
}

func TestWarmOnceFetchesTheLeadersSetOnAnotherReplica(t *testing.T) {
	f := newFixture(t, func(cfg *config.ArtifactsConfig) {
		cfg.PrefetchPlatforms = []string{"linux/amd64", "windows/amd64"}
		cfg.ColdServeWait = 50 * time.Millisecond
	})
	ctx := context.Background()
	for i, p := range [][2]string{{"linux", "amd64"}, {"windows", "amd64"}} {
		b := fakeArchive(1000)
		b[0] = byte(i + 1)
		f.up.release("0.162.0", p[0], p[1], b, []byte("b"))
	}
	_, err := f.st.GitOps().ApplySnapshot(ctx, domain.GitOpsSnapshot{Commit: "c", Fleets: []domain.Fleet{edgeFleet("0.162.0")}}, domain.GitOpsSync{})
	require.NoError(t, err)
	b := f.replica2()

	require.NoError(t, f.cache.PrefetchOnce(ctx)) // the leader creates the records and fetches
	require.NoError(t, b.WarmOnce(ctx))

	recs, _, err := f.st.Artifacts().List(ctx, store.ArtifactFilter{Version: "0.162.0"})
	require.NoError(t, err)
	require.Len(t, recs, 2)
	for i := range recs {
		assert.NoError(t, b.verifyLocal(b.path(&recs[i]), &recs[i]), "the file is on the disk of the second replica")
	}
	// a request there needs no further upstream fetch
	n := f.up.count("/v0.162.0/otelcol-contrib_0.162.0_linux_amd64.tar.gz")
	require.NoError(t, b.WarmOnce(ctx))
	assert.Equal(t, n, f.up.count("/v0.162.0/otelcol-contrib_0.162.0_linux_amd64.tar.gz"))
}

func TestWarmOnceSkipsMissingAndNotReadyRecordsAndCreatesNone(t *testing.T) {
	f := newFixture(t, func(cfg *config.ArtifactsConfig) { cfg.PrefetchPlatforms = []string{"linux/amd64", "windows/amd64"} })
	ctx := context.Background()
	f.up.release("0.162.0", "linux", "amd64", fakeArchive(1000), []byte("b"))
	_, err := f.st.GitOps().ApplySnapshot(ctx, domain.GitOpsSnapshot{Commit: "c", Fleets: []domain.Fleet{edgeFleet("0.162.0")}}, domain.GitOpsSync{})
	require.NoError(t, err)
	// linux/amd64: a record that another replica is downloading; windows/amd64: no record at all
	_, err = f.st.Artifacts().Upsert(ctx, domain.Artifact{
		ID: uuid.Must(uuid.NewV7()), Distribution: "otelcol-contrib", Version: "0.162.0", OS: "linux", Arch: "amd64", Format: "tar.gz",
		Filename: "otelcol-contrib_0.162.0_linux_amd64.tar.gz", Status: domain.ArtifactDownloading, CreatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	b := f.replica2()
	before, _, err := f.st.Artifacts().List(ctx, store.ArtifactFilter{})
	require.NoError(t, err)

	require.NoError(t, b.WarmOnce(ctx))

	after, _, err := f.st.Artifacts().List(ctx, store.ArtifactFilter{})
	require.NoError(t, err)
	assert.Len(t, after, len(before), "the warm pass creates no records")
	assert.Zero(t, f.up.count("/v0.162.0/otelcol-contrib_0.162.0_linux_amd64.tar.gz"), "and starts no download")
}

func TestWarmOnceEvictsButKeepsTheProtectedVersions(t *testing.T) {
	f := newFixture(t, func(cfg *config.ArtifactsConfig) { cfg.MaxCacheBytes = 1500 })
	ctx := context.Background()
	for i, v := range []string{"0.161.0", "0.162.0"} {
		b := fakeArchive(1000)
		b[0] = byte(i + 1)
		f.up.release(v, "linux", "amd64", b, []byte("b"))
		_, err := f.cache.Ensure(ctx, "otelcol-contrib", v, "linux", "amd64")
		require.NoError(t, err)
	}
	_, err := f.st.GitOps().ApplySnapshot(ctx, domain.GitOpsSnapshot{Commit: "c", Fleets: []domain.Fleet{edgeFleet("0.162.0")}}, domain.GitOpsSync{})
	require.NoError(t, err)
	file := func(v string) string {
		rec, err := f.st.Artifacts().Find(ctx, "otelcol-contrib", v, "linux", "amd64", "tar.gz")
		require.NoError(t, err)
		return f.cache.path(rec)
	}
	old := time.Now().Add(-48 * time.Hour)
	require.NoError(t, os.Chtimes(file("0.161.0"), old, old))

	require.NoError(t, f.cache.WarmOnce(ctx))

	_, err = os.Stat(file("0.161.0"))
	assert.True(t, os.IsNotExist(err), "an old version is evicted on any replica")
	_, err = os.Stat(file("0.162.0"))
	assert.NoError(t, err, "the target version stays")
}

func TestWarmOnceReturnsTheErrorOfAFailedFetchAndTheNextPassRetries(t *testing.T) {
	f := newFixture(t, func(cfg *config.ArtifactsConfig) { cfg.PrefetchPlatforms = []string{"linux/amd64"} })
	ctx := context.Background()
	archive := fakeArchive(1000)
	base := f.up.release("0.162.0", "linux", "amd64", archive, []byte("b"))
	_, err := f.st.GitOps().ApplySnapshot(ctx, domain.GitOpsSnapshot{Commit: "c", Fleets: []domain.Fleet{edgeFleet("0.162.0")}}, domain.GitOpsSync{})
	require.NoError(t, err)
	require.NoError(t, f.cache.PrefetchOnce(ctx))
	b := f.replica2()

	bad := append([]byte(nil), archive...)
	bad[0] ^= 0xff
	f.up.put(base, bad)
	require.Error(t, b.WarmOnce(ctx))
	f.up.put(base, archive)
	require.NoError(t, b.WarmOnce(ctx))
}

func TestRunWarmStopsOnCancel(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.cache.RunWarm(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("RunWarm did not stop")
	}
}

// lockedLog is a log destination that the goroutine of a fetch and the test can use together.
type lockedLog struct {
	mu sync.Mutex
	sb strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sb.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sb.String()
}

// A replica logs when its fetch of a file ends, and logs nothing when it has the file already: the operator waits for that line.
func TestFetchIntoTheLocalCacheIsLogged(t *testing.T) {
	f := newFixture(t, func(cfg *config.ArtifactsConfig) { cfg.PrefetchPlatforms = []string{"linux/amd64"} })
	ctx := context.Background()
	f.up.release("0.162.0", "linux", "amd64", fakeArchive(1000), []byte("b"))
	_, err := f.st.GitOps().ApplySnapshot(ctx, domain.GitOpsSnapshot{Commit: "c", Fleets: []domain.Fleet{edgeFleet("0.162.0")}}, domain.GitOpsSync{})
	require.NoError(t, err)
	require.NoError(t, f.cache.PrefetchOnce(ctx))

	logs := &lockedLog{}
	b := f.replica2()
	b.log = slog.New(slog.NewTextHandler(logs, nil))
	require.NoError(t, b.WarmOnce(ctx))
	assert.Contains(t, logs.String(), "artifact fetched into the local cache")
	assert.Contains(t, logs.String(), "version=0.162.0")

	again := &lockedLog{}
	b.log = slog.New(slog.NewTextHandler(again, nil))
	require.NoError(t, b.WarmOnce(ctx))
	assert.NotContains(t, again.String(), "fetched into the local cache")
}
