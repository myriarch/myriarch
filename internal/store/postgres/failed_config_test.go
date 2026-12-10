// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/myriarch/myriarch/internal/domain"
)

func TestClearFailedConfigOnApplied(t *testing.T) {
	db, ctx := newDB(t), ctxT(t)
	ag := db.Agents()
	id := upsert(t, ctx, db, agentSpec{host: "a", version: "0.166.0"})
	h1, h2 := domain.SHA256([]byte("one")), domain.SHA256([]byte("two"))
	state := func(st domain.RemoteConfigStatus, h domain.Hash) {
		t.Helper()
		mustNoErr(t, ag.SetRemoteConfigState(ctx, id, domain.RemoteConfigState{Status: st, LastHash: h}))
	}
	clear := func(step string, h domain.Hash, want bool) {
		t.Helper()
		got, err := ag.ClearFailedConfigOnApplied(ctx, id, h)
		mustNoErr(t, err)
		if got != want {
			t.Fatalf("%s: cleared=%v, want %v", step, got, want)
		}
	}
	marker := func() domain.Hash {
		a, err := ag.Get(ctx, id)
		mustNoErr(t, err)
		return a.Assignment.FailedConfigHash
	}

	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h1))
	state(domain.RemoteConfigApplied, h1)
	clear("no marker", h1, false)

	mustNoErr(t, ag.SetFailedConfig(ctx, id, h1))
	state(domain.RemoteConfigFailed, h1)
	clear("status failed", h1, false)
	if !marker().Equal(h1) {
		t.Fatal("the marker stays while the status is failed")
	}

	state(domain.RemoteConfigApplied, h2)
	clear("applied for another hash (h1)", h1, false)
	clear("applied for another hash (h2)", h2, false)
	if !marker().Equal(h1) {
		t.Fatal("the marker stays while another hash is applied")
	}

	state(domain.RemoteConfigApplied, h1)
	clear("applied for the marked hash", h1, true)
	if !marker().IsZero() {
		t.Fatal("the marker is cleared")
	}
	clear("second call", h1, false)

	// desired h2, marker h1 (set directly), applied h1
	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h2))
	mustNoErr(t, ag.SetFailedConfig(ctx, id, h1))
	state(domain.RemoteConfigApplied, h1)
	clear("desired is another hash", h1, false)

	// the restart retry budget is kept
	mustNoErr(t, ag.ClearFailedConfig(ctx, id))
	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h1))
	state(domain.RemoteConfigApplying, h1)
	rep := func(msg string) {
		t.Helper()
		_, err := ag.SetRestartReport(ctx, id, domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: h1, ErrorMessage: msg})
		mustNoErr(t, err)
	}
	rep(restartReportMsg)
	state(domain.RemoteConfigApplying, h1)
	rep(restartReportMsg)
	a, err := ag.Get(ctx, id)
	mustNoErr(t, err)
	if !a.Assignment.FailedConfigHash.Equal(h1) || !a.Assignment.RestartRetryConfigHash.Equal(h1) {
		t.Fatalf("the budget is exhausted and the hash marked: failed=%s retry=%s", a.Assignment.FailedConfigHash.Short(), a.Assignment.RestartRetryConfigHash.Short())
	}
	state(domain.RemoteConfigApplied, h1)
	clear("budget case", h1, true)
	a, err = ag.Get(ctx, id)
	mustNoErr(t, err)
	if !a.Assignment.FailedConfigHash.IsZero() || !a.Assignment.RestartRetryConfigHash.Equal(h1) {
		t.Fatalf("the marker is cleared and the budget kept: failed=%s retry=%s", a.Assignment.FailedConfigHash.Short(), a.Assignment.RestartRetryConfigHash.Short())
	}

	clear("empty hash", nil, false)
	got, err := ag.ClearFailedConfigOnApplied(ctx, domain.AgentID(uuid.New()), h1)
	mustNoErr(t, err)
	if got {
		t.Fatal("an unknown agent gives false")
	}
}
