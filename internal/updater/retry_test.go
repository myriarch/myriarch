// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeClock records the waits instead of sleeping.
type fakeClock struct {
	mu    sync.Mutex
	t     time.Time
	waits []time.Duration
	err   error // returned by sleep, for the cancelled-wait case
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	c.waits = append(c.waits, d)
	c.t = c.t.Add(d)
	return nil
}

func (c *fakeClock) options() retryOptions {
	return retryOptions{sleep: c.sleep, now: c.now, jitter: func(d time.Duration) time.Duration { return d }}
}

// scriptedTransport answers from a script: a status code, or an error.
type scriptedTransport struct {
	mu      sync.Mutex
	steps   []any // int, string (Retry-After with 503) or error
	calls   int
	bodies  []*trackedBody
	closed  int
	idleHit atomic.Bool
}

type trackedBody struct {
	io.Reader
	t *scriptedTransport
}

func (b *trackedBody) Close() error {
	b.t.mu.Lock()
	b.t.closed++
	b.t.mu.Unlock()
	return nil
}

func (s *scriptedTransport) CloseIdleConnections() { s.idleHit.Store(true) }

func (s *scriptedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	i := s.calls
	s.calls++
	s.mu.Unlock()
	step := s.steps[len(s.steps)-1]
	if i < len(s.steps) {
		step = s.steps[i]
	}
	mk := func(code int, ra string) *http.Response {
		h := http.Header{}
		if ra != "" {
			h.Set("Retry-After", ra)
		}
		b := &trackedBody{Reader: strings.NewReader("body"), t: s}
		s.mu.Lock()
		s.bodies = append(s.bodies, b)
		s.mu.Unlock()
		return &http.Response{StatusCode: code, Status: fmt.Sprintf("%d %s", code, http.StatusText(code)), Header: h, Body: b, Request: req}
	}
	switch v := step.(type) {
	case int:
		return mk(v, ""), nil
	case string:
		return mk(503, v), nil
	case error:
		return nil, v
	}
	panic("bad step")
}

func get(t *testing.T, rt http.RoundTripper, method string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, "https://fleet.example.com/api/v1/artifacts/x", nil)
	require.NoError(t, err)
	return rt.RoundTrip(req)
}

func TestRetryTransportRetriesTransientAnswers(t *testing.T) {
	for _, code := range []int{429, 502, 503, 504} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			clk := newFakeClock()
			st := &scriptedTransport{steps: []any{code, code, 200}}
			rt := newRetryTransport(st, nil, clk.options())
			resp, err := get(t, rt, http.MethodGet)
			require.NoError(t, err)
			assert.Equal(t, 200, resp.StatusCode)
			assert.Equal(t, 3, st.calls)
			assert.Equal(t, []time.Duration{10 * time.Second, 20 * time.Second}, clk.waits)
			assert.Equal(t, 2, st.closed, "the bodies of the failed attempts are closed")
			b, _ := io.ReadAll(resp.Body)
			assert.Equal(t, "body", string(b))
		})
	}
}

func TestRetryTransportRetriesTransientErrors(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}
	cases := map[string]error{
		"dial":        refused,
		"read error":  &net.OpError{Op: "read", Net: "tcp", Err: errors.New("x")},
		"eof":         io.EOF,
		"unexpected":  io.ErrUnexpectedEOF,
		"dns timeout": &net.DNSError{Err: "i/o timeout", IsTimeout: true},
		"dns temp":    &net.DNSError{Err: "try again", IsTemporary: true},
		"timeout":     timeoutErr{},
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			clk := newFakeClock()
			wantRetry := name != "read error"
			st := &scriptedTransport{steps: []any{e, 200}}
			rt := newRetryTransport(st, nil, clk.options())
			resp, err := get(t, rt, http.MethodGet)
			if wantRetry {
				require.NoError(t, err)
				assert.Equal(t, 200, resp.StatusCode)
				assert.Equal(t, 2, st.calls)
			} else {
				require.Error(t, err)
				assert.Equal(t, 1, st.calls)
			}
		})
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "net/http: timeout awaiting response headers" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestRetryTransportDoesNotRetryOtherAnswers(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 500, 501} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			clk := newFakeClock()
			st := &scriptedTransport{steps: []any{code, 200}}
			rt := newRetryTransport(st, nil, clk.options())
			resp, err := get(t, rt, http.MethodGet)
			require.NoError(t, err)
			assert.Equal(t, code, resp.StatusCode)
			assert.Equal(t, 1, st.calls)
			assert.Empty(t, clk.waits)
		})
	}
}

func TestRetryTransportDoesNotRetryNonTransientErrors(t *testing.T) {
	for name, e := range map[string]error{
		"plain":    errors.New("unsupported protocol scheme"),
		"dns miss": &net.DNSError{Err: "no such host", IsNotFound: true},
		"unknown":  &net.OpError{Op: "read", Net: "tcp", Err: errors.New("y")},
	} {
		t.Run(name, func(t *testing.T) {
			st := &scriptedTransport{steps: []any{e, 200}}
			rt := newRetryTransport(st, nil, newFakeClock().options())
			_, err := get(t, rt, http.MethodGet)
			require.Error(t, err)
			assert.Equal(t, 1, st.calls)
		})
	}
}

func TestRetryTransportGetOnly(t *testing.T) {
	st := &scriptedTransport{steps: []any{503, 200}}
	rt := newRetryTransport(st, nil, newFakeClock().options())
	resp, err := get(t, rt, http.MethodPost)
	require.NoError(t, err)
	assert.Equal(t, 503, resp.StatusCode)
	assert.Equal(t, 1, st.calls)
}

func TestRetryTransportRetryAfter(t *testing.T) {
	clk := newFakeClock()
	date := clk.now().Add(45 * time.Second).UTC().Format(http.TimeFormat)
	cases := []struct {
		header string
		want   time.Duration
	}{
		{"7", 7 * time.Second},
		{date, 45 * time.Second},
		{"600", 120 * time.Second},
		{clk.now().Add(time.Hour).UTC().Format(http.TimeFormat), 120 * time.Second},
		{"soon", 10 * time.Second},
		{"-5", 10 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.header, func(t *testing.T) {
			c := newFakeClock()
			st := &scriptedTransport{steps: []any{tc.header, 200}}
			rt := newRetryTransport(st, nil, c.options())
			resp, err := get(t, rt, http.MethodGet)
			require.NoError(t, err)
			assert.Equal(t, 200, resp.StatusCode)
			require.Len(t, c.waits, 1)
			assert.Equal(t, tc.want, c.waits[0])
		})
	}
}

func TestRetryTransportBudgetEndsWithAStatusError(t *testing.T) {
	clk := newFakeClock()
	st := &scriptedTransport{steps: []any{503}}
	rt := newRetryTransport(st, nil, clk.options())
	resp, err := get(t, rt, http.MethodGet)
	require.Error(t, err)
	assert.Nil(t, resp, "never a response together with an error")
	assert.Equal(t, downloadMaxAttempts, st.calls)
	assert.Contains(t, err.Error(), fmt.Sprintf("download failed after %d attempts in 4m30s: last answer 503 Service Unavailable", downloadMaxAttempts))
	assert.Equal(t, st.calls, st.closed)
	assert.Equal(t, []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 120 * time.Second}, clk.waits)
}

func TestRetryTransportBudgetEndsWithAnErrorText(t *testing.T) {
	clk := newFakeClock()
	st := &scriptedTransport{steps: []any{&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}}}
	rt := newRetryTransport(st, nil, clk.options())
	resp, err := get(t, rt, http.MethodGet)
	assert.Nil(t, resp)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attempts in")
	assert.Contains(t, err.Error(), "last error: dial tcp: connect: connection refused")
}

func TestRetryTransportTimeBudgetStopsEarly(t *testing.T) {
	clk := newFakeClock()
	st := &scriptedTransport{steps: []any{"120"}}
	o := clk.options()
	o.budget = 5 * time.Minute
	rt := newRetryTransport(st, nil, o)
	_, err := get(t, rt, http.MethodGet)
	require.Error(t, err)
	// attempts at 0, 120, 240 s; the wait after the third would end at 360 s
	assert.Equal(t, 3, st.calls)
	assert.Contains(t, err.Error(), "after 3 attempts")
}

func TestRetryTransportStopsWhenTheContextEnds(t *testing.T) {
	clk := newFakeClock()
	clk.err = context.Canceled
	st := &scriptedTransport{steps: []any{503, 200}}
	rt := newRetryTransport(st, nil, clk.options())
	_, err := get(t, rt, http.MethodGet)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, st.calls)

	// an already cancelled context is never retried
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	st2 := &scriptedTransport{steps: []any{context.Canceled, 200}}
	rt2 := newRetryTransport(st2, nil, newFakeClock().options())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://fleet.example.com/x", nil)
	_, err = rt2.RoundTrip(req)
	require.Error(t, err)
	assert.Equal(t, 1, st2.calls)
}

func TestRetryTransportWaitEndsAtOnceOnContextCancel(t *testing.T) {
	st := &scriptedTransport{steps: []any{503, 200}}
	rt := newRetryTransport(st, nil, retryOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://fleet.example.com/x", nil)
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := rt.RoundTrip(req)
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, 1, st.calls)
}

func TestRetryTransportForwardsCloseIdleConnections(t *testing.T) {
	st := &scriptedTransport{steps: []any{200}}
	c := &http.Client{Transport: newRetryTransport(st, nil, retryOptions{})}
	c.CloseIdleConnections()
	assert.True(t, st.idleHit.Load())
}

func TestRetryTransportLogsNoHeaderValue(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	st := &scriptedTransport{steps: []any{503, 200}}
	rt := newRetryTransport(st, log, newFakeClock().options())
	req, _ := http.NewRequest(http.MethodGet, "https://fleet.example.com/x", nil)
	req.Header.Set("Authorization", "Bearer myrd_secret")
	_, err := rt.RoundTrip(req)
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "attempt=1")
	assert.Contains(t, buf.String(), "level=WARN")
	assert.NotContains(t, buf.String(), "myrd_secret")
}

// The tests below run real servers through newDownloadClientOpts.

func fastClient(t *testing.T, cfg Config) (*http.Client, *fakeClock) {
	t.Helper()
	clk := newFakeClock()
	c, err := newDownloadClientOpts(cfg, nil, clk.options())
	require.NoError(t, err)
	return c, clk
}

func TestDownloadClientRetriesAServerThatAnswers503ThenServes(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) <= 2 {
			w.Header().Set("Retry-After", "10")
			http.Error(w, "warming", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("the archive"))
	}))
	defer srv.Close()
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{srv.URL + "/"}
	c, clk := fastClient(t, cfg)
	resp, err := c.Get(srv.URL + "/a")
	require.NoError(t, err)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	assert.Equal(t, "the archive", string(b))
	assert.Equal(t, []time.Duration{10 * time.Second, 10 * time.Second}, clk.waits)
}

func TestDownloadClientRetriesARefusedConnection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{"http://" + addr + "/"}
	c, clk := fastClient(t, cfg)
	// the server comes up while the updater waits
	var srv *httptest.Server
	o := clk.options()
	o.sleep = func(ctx context.Context, d time.Duration) error {
		if srv == nil {
			l, err := net.Listen("tcp", addr)
			require.NoError(t, err)
			srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
			srv.Listener = l
			srv.Start()
		}
		return clk.sleep(ctx, d)
	}
	c, err = newDownloadClientOpts(cfg, nil, o)
	require.NoError(t, err)
	t.Cleanup(func() {
		if srv != nil {
			srv.Close()
		}
	})
	resp, err := c.Get("http://" + addr + "/a")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, 200, resp.StatusCode)
	assert.Len(t, clk.waits, 1)
}

func TestDownloadClientRetriesAHeaderTimeout(t *testing.T) {
	var n atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	defer close(release)
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{srv.URL + "/"}
	cfg.Update.DownloadHeaderTimeout = Duration(100 * time.Millisecond)
	c, clk := fastClient(t, cfg)
	resp, err := c.Get(srv.URL + "/a")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, 200, resp.StatusCode)
	assert.Len(t, clk.waits, 1)
}

func TestDownloadClientDoesNotRetryOtherAnswers(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 500} {
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n.Add(1)
			http.Error(w, "no", code)
		}))
		cfg := defaultConfigFor("linux")
		cfg.Update.AllowedURLPrefixes = []string{srv.URL + "/"}
		c, _ := fastClient(t, cfg)
		resp, err := c.Get(srv.URL + "/a")
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, code, resp.StatusCode)
		assert.EqualValues(t, 1, n.Load(), "status %d", code)
		srv.Close()
	}
}

func TestDownloadClientDoesNotRetryACertificateError(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1) }))
	defer srv.Close()
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{srv.URL + "/"}
	c, clk := fastClient(t, cfg)
	_, err := c.Get(srv.URL + "/a")
	require.Error(t, err)
	assert.Empty(t, clk.waits)
	assert.EqualValues(t, 0, n.Load())
	assert.NotContains(t, err.Error(), "attempts")
}

func TestDownloadClientRedirectHopsKeepTheirChecks(t *testing.T) {
	var evilHits, hops atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { evilHits.Add(1) }))
	defer evil.Close()
	var good *httptest.Server
	good = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/artifacts/out":
			http.Redirect(w, r, evil.URL+"/x", http.StatusFound)
		case "/api/v1/artifacts/hop":
			http.Redirect(w, r, "/api/v1/artifacts/flaky", http.StatusFound)
		case "/api/v1/artifacts/flaky":
			if hops.Add(1) <= 1 {
				http.Error(w, "warming", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer good.Close()
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{good.URL + "/api/v1/artifacts/"}
	c, clk := fastClient(t, cfg)

	_, err := c.Get(good.URL + "/api/v1/artifacts/out")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not below an allowed URL prefix")
	assert.EqualValues(t, 0, evilHits.Load())
	assert.Empty(t, clk.waits)

	resp, err := c.Get(good.URL + "/api/v1/artifacts/hop")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, 200, resp.StatusCode)
	assert.Len(t, clk.waits, 1, "the retried hop is retried per hop")
}

func TestDownloadClientRefusesHTTPSToHTTPRedirectWithoutRetry(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer plain.Close()
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/a", http.StatusFound)
	}))
	defer tlsSrv.Close()
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{tlsSrv.URL + "/", plain.URL + "/"}
	cfg.Server.CAFile = writeArchive(t, tlsCertPEM(tlsSrv))
	c, clk := fastClient(t, cfg)
	_, err := c.Get(tlsSrv.URL + "/a")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "https to http refused")
	assert.Empty(t, clk.waits)
}

func TestDownloadHeaderTimeoutIsUsed(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	cfg := defaultConfigFor("linux")
	cfg.Update.AllowedURLPrefixes = []string{srv.URL + "/"}
	cfg.Update.DownloadHeaderTimeout = Duration(80 * time.Millisecond)
	c, clk := fastClient(t, cfg)
	_, err := c.Get(srv.URL + "/a")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attempts")
	assert.Contains(t, err.Error(), "timeout awaiting response headers")
	assert.Len(t, clk.waits, downloadMaxAttempts-1)
}

func TestRetryableErrorNeverRetriesCertificateErrors(t *testing.T) {
	for name, e := range map[string]error{
		"unknown authority": x509.UnknownAuthorityError{},
		"hostname":          x509.HostnameError{Host: "fleet.example.com"},
		"invalid":           x509.CertificateInvalidError{Reason: x509.Expired},
		"verification":      &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
		"wrapped":           fmt.Errorf("Get: %w", &net.OpError{Op: "dial", Err: x509.UnknownAuthorityError{}}),
	} {
		assert.False(t, retryableError(e), name)
	}
}
