// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/rollout/memstore"
	"github.com/myriarch/myriarch/internal/store"
)

const restartReportMsg = "Remote configuration application was interrupted by a Supervisor restart"

// restartSequence runs the rules of SetRestartReport and returns one line per
// step: the outcome, the status, the failed marker and the retry marker.
func restartSequence(t *testing.T, ag store.AgentStore, id domain.AgentID) []string {
	t.Helper()
	ctx := ctxT(t)
	h1, h2 := domain.SHA256([]byte("one")), domain.SHA256([]byte("two"))
	var out []string
	snap := func(step string, oc store.RestartReportOutcome) {
		a, err := ag.Get(ctx, id)
		mustNoErr(t, err)
		out = append(out, fmt.Sprintf("%s: %s status=%s failed=%s retry=%s", step, oc, a.RemoteConfig.Status, a.Assignment.FailedConfigHash.Short(), a.Assignment.RestartRetryConfigHash.Short()))
	}
	report := func(step string, h domain.Hash, msg string) {
		res, err := ag.SetRestartReport(ctx, id, domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: h, ErrorMessage: msg})
		mustNoErr(t, err)
		a, err := ag.Get(ctx, id)
		mustNoErr(t, err)
		if !res.Desired.Equal(a.Assignment.DesiredConfigHash) || !res.Failed.Equal(a.Assignment.FailedConfigHash) || !res.Retry.Equal(a.Assignment.RestartRetryConfigHash) {
			t.Errorf("%s: the result carries other hashes than the stored row", step)
		}
		snap(step, res.Outcome)
	}
	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h1))
	report("grant", h1, restartReportMsg)
	report("repeat", h1, restartReportMsg)
	report("repeat again", h1, restartReportMsg)
	// the supervisor applies the offer again and restarts a second time: the
	// stored status differs from the report
	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h1)) // unchanged: keeps the marker
	report("exhausted after another message", h1, restartReportMsg+" (again)")
	report("hash already failed", h1, restartReportMsg+" (third)")
	mustNoErr(t, ag.ClearFailedConfig(ctx, id))
	snap("cleared", "-")
	report("grant after clear", h1, restartReportMsg+" (fourth)")
	mustNoErr(t, ag.SetDesiredConfig(ctx, []domain.AgentID{id}, h2))
	snap("new desired", "-")
	report("grant for the new hash", h2, restartReportMsg)
	report("not the desired hash", h1, restartReportMsg)
	return out
}

func TestSetRestartReportFollowsTheRules(t *testing.T) {
	db := newDB(t)
	id := upsert(t, ctxT(t), db, agentSpec{host: "a", version: "0.166.0"})
	got := restartSequence(t, db.Agents(), id)

	ms := memstore.New()
	mid := domain.AgentID(uuid.New())
	ms.PutAgent(domain.Agent{ID: mid, Kind: domain.AgentKindCollector})
	want := restartSequence(t, ms.Agents(), mid)

	if len(got) != len(want) {
		t.Fatalf("steps: %d vs %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("postgres and memstore differ at step %d:\n  postgres: %s\n  memstore: %s", i, got[i], want[i])
		}
	}
	for _, line := range got {
		t.Log(line)
	}
	outcomes := []store.RestartReportOutcome{store.RestartReportGranted, store.RestartReportRepeat, store.RestartReportRepeat,
		store.RestartReportExhausted, store.RestartReportStored, "-", store.RestartReportGranted, "-", store.RestartReportGranted, store.RestartReportStored}
	for i, oc := range outcomes {
		if !strings.Contains(got[i], ": "+string(oc)+" ") {
			t.Errorf("step %d: want outcome %s: %s", i, oc, got[i])
		}
	}
}

func TestSetRestartReportOfAMissingAgentIsNotFound(t *testing.T) {
	db := newDB(t)
	_, err := db.Agents().SetRestartReport(ctxT(t), domain.AgentID(uuid.New()), domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: domain.SHA256([]byte("x"))})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("a missing agent is ErrNotFound")
	}
}
