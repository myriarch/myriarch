// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Budget of the download retries. A download makes at most downloadMaxAttempts
// attempts, and no new attempt starts later than downloadRetryBudget after the
// first one. The wait after the n-th failed attempt is downloadRetryBase
// doubled n-1 times, capped at downloadRetryMaxWait, with a jitter of up to
// 20 percent downwards: 10 s, 20 s, 40 s, 80 s and 120 s, 270 s in all, so an
// outage of the server or the mirror that ends within about three and a half
// minutes never fails the target. A cold server replica holds a download for
// up to 50 s and then answers 503 with Retry-After; its attempts also fit.
const (
	downloadMaxAttempts      = 6
	downloadRetryBudget      = 6 * time.Minute
	downloadRetryBase        = 10 * time.Second
	downloadRetryMaxWait     = 120 * time.Second
	downloadRetryAfterMax    = 120 * time.Second
	downloadRetryDrainBytes  = 4096
	downloadRetryJitterRatio = 0.2
)

// retryOptions makes the clock, the waits and the budget injectable.
type retryOptions struct {
	sleep       func(ctx context.Context, d time.Duration) error
	now         func() time.Time
	jitter      func(d time.Duration) time.Duration
	maxAttempts int
	budget      time.Duration
}

// retryTransport retries GET requests that failed before a response body
// arrived for transient reasons. It never returns a response together with
// an error, and it never logs a header value (the download token travels in
// the Authorization header).
type retryTransport struct {
	inner http.RoundTripper
	log   *slog.Logger
	opts  retryOptions
}

func newRetryTransport(inner http.RoundTripper, log *slog.Logger, o retryOptions) *retryTransport {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.sleep == nil {
		o.sleep = sleepCtx
	}
	if o.now == nil {
		o.now = time.Now
	}
	if o.jitter == nil {
		o.jitter = func(d time.Duration) time.Duration {
			return d - time.Duration(rand.Float64()*downloadRetryJitterRatio*float64(d))
		}
	}
	if o.maxAttempts <= 0 {
		o.maxAttempts = downloadMaxAttempts
	}
	if o.budget <= 0 {
		o.budget = downloadRetryBudget
	}
	return &retryTransport{inner: inner, log: log, opts: o}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// CloseIdleConnections lets http.Client pass the call of the package syncer
// on to the wrapped transport: every download builds its own transport.
func (t *retryTransport) CloseIdleConnections() {
	if c, ok := t.inner.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

func (t *retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return t.inner.RoundTrip(req)
	}
	ctx := req.Context()
	start := t.opts.now()
	for attempt := 1; ; attempt++ {
		resp, err := t.inner.RoundTrip(req)
		var cause string
		var retryAfter time.Duration
		var hasRetryAfter bool
		var last func() string
		switch {
		case err != nil:
			if ctx.Err() != nil || !retryableError(err) {
				return nil, err
			}
			cause = errorCause(err)
			last = func() string { return "last error: " + err.Error() }
		case retryableStatus(resp.StatusCode):
			retryAfter, hasRetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), t.opts.now())
			status := resp.Status
			cause = "answer " + status
			last = func() string { return "last answer " + status }
			drainClose(resp.Body)
		default:
			return resp, nil
		}
		wait := backoffWait(attempt)
		if hasRetryAfter {
			wait = retryAfter
		} else {
			wait = t.opts.jitter(wait)
		}
		elapsed := t.opts.now().Sub(start)
		if attempt >= t.opts.maxAttempts || elapsed+wait > t.opts.budget {
			return nil, fmt.Errorf("download failed after %d attempts in %s: %s",
				attempt, elapsed.Round(time.Second), last())
		}
		t.log.Warn("download attempt failed; retrying", "attempt", attempt,
			"maxAttempts", t.opts.maxAttempts, "cause", cause, "wait", wait.Round(time.Millisecond).String())
		if serr := t.opts.sleep(ctx, wait); serr != nil {
			return nil, serr
		}
	}
}

func drainClose(body io.ReadCloser) {
	_, _ = io.CopyN(io.Discard, body, downloadRetryDrainBytes)
	_ = body.Close()
}

// backoffWait is the computed wait after the n-th failed attempt (1-based).
func backoffWait(n int) time.Duration {
	w := downloadRetryBase
	for i := 1; i < n && w < downloadRetryMaxWait; i++ {
		w *= 2
	}
	if w > downloadRetryMaxWait {
		w = downloadRetryMaxWait
	}
	return w
}

func retryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// parseRetryAfter reads delta-seconds or an HTTP date, capped at
// downloadRetryAfterMax. ok is false for an absent or invalid value.
func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	var d time.Duration
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs < 0 {
			return 0, false
		}
		if secs > int64(downloadRetryAfterMax/time.Second) {
			return downloadRetryAfterMax, true
		}
		d = time.Duration(secs) * time.Second
	} else if at, err := http.ParseTime(v); err == nil {
		d = at.Sub(now)
		if d < 0 {
			d = 0
		}
	} else {
		return 0, false
	}
	if d > downloadRetryAfterMax {
		d = downloadRetryAfterMax
	}
	return d, true
}

// retryableError reports whether err of a request without a response is
// transient. Certificate errors are never retried.
func retryableError(err error) bool {
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verify *tls.CertificateVerificationError
	if errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) || errors.As(err, &verify) {
		return false
	}
	if errors.Is(err, context.Canceled) || (errors.Is(err, context.DeadlineExceeded) && !isNetTimeout(err)) {
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return dns.IsTimeout || dns.IsTemporary
	}
	if isNetTimeout(err) {
		return true
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || isWinsockReset(err) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	return false
}

func isNetTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func errorCause(err error) string {
	if isNetTimeout(err) {
		return "timeout"
	}
	return err.Error()
}
