// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package pgtest

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// majorOf returns the major version of a PostgreSQL version string such as "15.13.0" or "17".
func majorOf(v string) (int, bool) {
	first, _, _ := strings.Cut(strings.TrimSpace(v), ".")
	n, err := strconv.Atoi(first)
	return n, err == nil && n > 0
}

func TestMajorOf(t *testing.T) {
	for in, want := range map[string]int{"15.13.0": 15, "17.5.0": 17, "17": 17, " 16.4 ": 16} {
		if got, ok := majorOf(in); !ok || got != want {
			t.Errorf("majorOf(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "x.1", "0.1", "-1"} {
		if _, ok := majorOf(in); ok {
			t.Errorf("majorOf(%q) must fail", in)
		}
	}
}

// A leg of the database matrix that asks for a PostgreSQL version (PGTEST_PG_VERSION) must run on exactly that major, so that it can
// never pass on the wrong one. It logs the version of the server, so that the log of every leg names it. With an external server
// (PGTEST_DSN) the version is the one of that server and not a choice of the test run; the test only logs it.
func TestServerRunsTheRequestedMajor(t *testing.T) {
	if os.Getenv("PGTEST_SKIP") != "" {
		t.Skip("PGTEST_SKIP is set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	srv, err := Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := srv.Stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()
	conn, err := srv.adminConnect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var num int
	var text string
	if err := conn.QueryRow(ctx, "SELECT current_setting('server_version_num')::int, current_setting('server_version')").Scan(&num, &text); err != nil {
		t.Fatal(err)
	}
	major := num / 10000
	t.Logf("PostgreSQL %s (server_version_num %d, requested %q, external %v)", text, num, string(Version), srv.IsExternal())
	if srv.IsExternal() {
		return
	}
	want, ok := majorOf(string(Version))
	if !ok {
		t.Fatalf("PGTEST_PG_VERSION %q is not a PostgreSQL version", string(Version))
	}
	if major != want {
		t.Fatalf("the embedded server runs PostgreSQL %d (%s), but the version %q was requested", major, text, string(Version))
	}
}
