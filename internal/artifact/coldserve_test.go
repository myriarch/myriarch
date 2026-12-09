// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package artifact

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/config"
	"github.com/myriarch/myriarch/internal/domain"
)

const coldBase = "/v0.162.0/otelcol-contrib_0.162.0_linux_amd64.tar.gz"

func coldServes(t *testing.T, f *fixture, outcome string) float64 {
	t.Helper()
	mfs, err := f.reg.Gather()
	require.NoError(t, err)
	for _, mf := range mfs {
		if mf.GetName() != "myriarch_artifact_cold_serves_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "outcome" && l.GetValue() == outcome {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func withColdWait(d time.Duration) func(cfg *config.ArtifactsConfig) {
	return func(cfg *config.ArtifactsConfig) { cfg.ColdServeWait = d }
}

func TestColdServeDefaultWait(t *testing.T) {
	assert.Equal(t, 50*time.Second, config.Default().Artifacts.ColdServeWait)
}

func TestColdServeServesAFileThatArrivesWithinTheWait(t *testing.T) {
	s := newServeFixture(t, withColdWait(5*time.Second))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	s.up.delay = 100 * time.Millisecond
	w := s.get(s.path(), s.headers)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, s.archive, w.Body.Bytes())
	assert.Equal(t, 1.0, coldServes(t, s.fixture, "served"))
	assert.Equal(t, 0.0, coldServes(t, s.fixture, "deferred"))
}

func TestColdServeTenConcurrentRequestsFetchOnce(t *testing.T) {
	s := newServeFixture(t, withColdWait(5*time.Second))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	before := s.up.count(coldBase)
	s.up.delay = 100 * time.Millisecond
	done := make(chan int, 10)
	for i := 0; i < 10; i++ {
		go func() { done <- s.get(s.path(), s.headers).Code }()
	}
	for i := 0; i < 10; i++ {
		assert.Equal(t, http.StatusOK, <-done)
	}
	assert.Equal(t, before+1, s.up.count(coldBase))
}

func TestColdServeDefersBeyondTheWaitAndTheFetchCompletes(t *testing.T) {
	s := newServeFixture(t, withColdWait(100*time.Millisecond))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	before := s.up.count(coldBase)
	release := s.up.block()
	defer release()

	w := s.get(s.path(), s.headers)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "10", w.Header().Get("Retry-After"))
	assert.Equal(t, 1.0, coldServes(t, s.fixture, "deferred"))
	assert.Equal(t, 1.0, counter(t, s.fixture, "error"))

	// the fetch goes on without the request and ends in place
	release()
	require.Eventually(t, func() bool {
		return s.cache.verifyLocal(s.cache.path(s.art), s.art) == nil
	}, 5*time.Second, 10*time.Millisecond)
	// the next request gets the file and needs no further fetch
	fetched := s.up.count(coldBase)
	assert.Equal(t, before+1, fetched)
	w = s.get(s.path(), s.headers)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, s.archive, w.Body.Bytes())
	assert.Equal(t, fetched, s.up.count(coldBase))
}

func TestColdServeDeferredRequestJoinsTheRunningFetch(t *testing.T) {
	s := newServeFixture(t, withColdWait(50*time.Millisecond))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	before := s.up.count(coldBase)
	release := s.up.block()
	defer release()
	for i := 0; i < 3; i++ {
		assert.Equal(t, http.StatusServiceUnavailable, s.get(s.path(), s.headers).Code)
	}
	release()
	require.Eventually(t, func() bool { return s.cache.verifyLocal(s.cache.path(s.art), s.art) == nil }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, before+1, s.up.count(coldBase), "the deferred requests share one fetch")
}

func TestColdServeWaitZeroAnswersAtOnce(t *testing.T) {
	s := newServeFixture(t, withColdWait(0))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	s.up.delay = 100 * time.Millisecond
	w := s.get(s.path(), s.headers)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "10", w.Header().Get("Retry-After"))
	// the fetch started in the background
	require.Eventually(t, func() bool { return s.cache.verifyLocal(s.cache.path(s.art), s.art) == nil }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, http.StatusOK, s.get(s.path(), s.headers).Code)
	// a file that is there is served at once, with no wait at all
	assert.Equal(t, 1.0, coldServes(t, s.fixture, "deferred"))
	assert.Equal(t, 0.0, coldServes(t, s.fixture, "served"))
}

func TestColdServeFailedFetchIsRetriedByTheNextRequest(t *testing.T) {
	s := newServeFixture(t, withColdWait(5*time.Second))
	path := s.cache.path(s.art)
	require.NoError(t, os.Remove(path))
	good := s.archive
	bad := append([]byte(nil), good...)
	bad[0] ^= 0xff
	s.up.put(coldBase, bad) // the pinned SHA-256 rejects it

	w := s.get(s.path(), s.headers)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Empty(t, w.Header().Get("Retry-After"), "a failed fetch is no deferral")
	assert.Equal(t, 1.0, coldServes(t, s.fixture, "failed"))
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err), "no partial or wrong file is left in place")
	rec, err := s.st.Artifacts().Get(context.Background(), s.art.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ArtifactReady, rec.Status, "the record stays ready")

	s.up.put(coldBase, good)
	w = s.get(s.path(), s.headers)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, good, w.Body.Bytes())
	assert.Equal(t, 1.0, coldServes(t, s.fixture, "served"))
}

func TestColdServeClientThatLeavesGetsNoAnswerAndTheFetchCompletes(t *testing.T) {
	s := newServeFixture(t, withColdWait(5*time.Second))
	require.NoError(t, os.Remove(s.cache.path(s.art)))
	release := s.up.block()
	defer release()

	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest(http.MethodGet, s.path(), nil).WithContext(ctx)
	for k, v := range s.headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); s.mux.ServeHTTP(w, r) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the request did not return after the client left")
	}
	assert.Equal(t, http.StatusOK, w.Code, "nothing was written")
	assert.Zero(t, w.Body.Len())
	assert.Empty(t, w.Header().Get("Retry-After"))
	assert.Equal(t, 0.0, coldServes(t, s.fixture, "deferred")+coldServes(t, s.fixture, "failed")+coldServes(t, s.fixture, "served"))

	release()
	require.Eventually(t, func() bool { return s.cache.verifyLocal(s.cache.path(s.art), s.art) == nil }, 5*time.Second, 10*time.Millisecond)
}

func TestColdServeAFileThatVerifiesIsNotCounted(t *testing.T) {
	s := newServeFixture(t, withColdWait(0))
	require.Equal(t, http.StatusOK, s.get(s.path(), s.headers).Code)
	assert.Equal(t, 0.0, coldServes(t, s.fixture, "served")+coldServes(t, s.fixture, "deferred")+coldServes(t, s.fixture, "failed"))
}
