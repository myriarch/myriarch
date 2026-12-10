// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package opamp_test

import (
	"context"
	"testing"
	"time"

	"github.com/open-telemetry/opamp-go/protobufs"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/testutil/pgtest"
)

// restartMsg is the text that a supervisor of 0.166.0 or newer reports for an
// apply that a restart interrupted.
const restartMsg = "Remote configuration application was interrupted by a Supervisor restart"

var rcsFailed = protobufs.RemoteConfigStatuses_RemoteConfigStatuses_FAILED

// restartFullState is the full-state message of a restarted supervisor that
// reports FAILED with a message for hash.
func restartFullState(id domain.AgentID, host string, hash []byte, msg string) *protobufs.AgentToServer {
	m := staleFullState(id, host, rcsFailed, hash)
	m.RemoteConfigStatus.ErrorMessage = msg
	return m
}

// restartOnNewConnection ends the connection of a and connects again, as a
// restart of the supervisor does; the full state reports FAILED with msg.
func restartOnNewConnection(t *testing.T, r *rig, a *rawAgent, id domain.AgentID, hash []byte, msg string) (*rawAgent, *protobufs.ServerToAgent) {
	t.Helper()
	a.close()
	eventually(t, "offline after the restart", 5*time.Second, func() bool { return !r.agent(id).IsOnline() })
	b := r.connect("", id, capsCollector)
	b.seq = 7
	if m := staleHeartbeat(b); m.Flags&flagFullState == 0 || m.RemoteConfig != nil {
		t.Fatalf("the first message of a connection asks for the full state and offers nothing yet: %v", m)
	}
	b.send(restartFullState(id, "edge-1", hash, msg))
	return b, b.mustRecv()
}

func restartRetryHash(r *rig, id domain.AgentID) domain.Hash {
	return r.agent(id).Assignment.RestartRetryConfigHash
}

func TestRestartDuringApplyIsOfferedOnceMoreAndEndsApplied(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")

	b, m := restartOnNewConnection(t, r, a, id, hash, restartMsg)
	got, _ := remoteBody(t, m)
	if string(got) != string(hash) {
		t.Fatalf("the hash is offered once more in the reply to the report: %x", got)
	}
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.IsZero() || !restartRetryHash(r, id).Equal(hash) || ag.RemoteConfig.Status != domain.RemoteConfigFailed {
		t.Fatalf("granted: failed=%x marker=%x status=%s", ag.Assignment.FailedConfigHash, restartRetryHash(r, id), ag.RemoteConfig.Status)
	}
	if st := ag.ConfigSyncState(); st == domain.ConfigSyncFailed {
		t.Fatal("the target is not failed while the retry is open")
	}
	r.waitEvent(id, domain.AgentEventConfigFailed)
	evs, err := r.db.Agents().ListEvents(context.Background(), id, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	var retryEvents int
	for _, e := range evs {
		if e.Type == domain.AgentEventConfigFailed && e.Details["restartRetry"] == true {
			retryEvents++
		}
	}
	if retryEvents != 1 {
		t.Fatalf("one config_failed event with restartRetry: %d", retryEvents)
	}

	// the supervisor applies the offer
	b.send(statusMsg(hash, rcsApplying, ""))
	b.mustRecv()
	b.send(statusMsg(hash, rcsApplied, ""))
	if m := b.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("applied: no offer")
	}
	eventually(t, "in sync", 5*time.Second, func() bool { return r.agent(id).ConfigSyncState() == domain.ConfigSyncInSync })
}

func TestRestartReportRepeatedByTheFullStateReplyDoesNotFail(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	b, _ := restartOnNewConnection(t, r, a, id, hash, restartMsg)

	// the full-state reply and a later reconnect repeat the same report
	b.send(restartFullState(id, "edge-1", hash, restartMsg))
	b.mustRecv()
	b.close()
	eventually(t, "offline", 5*time.Second, func() bool { return !r.agent(id).IsOnline() })
	c := r.connect("", id, capsCollector)
	staleHeartbeat(c)
	c.send(restartFullState(id, "edge-1", hash, restartMsg))
	c.mustRecv()

	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.IsZero() || ag.ConfigSyncState() == domain.ConfigSyncFailed {
		t.Fatal("a repeat of the same report is never a second failure")
	}
	if !restartRetryHash(r, id).Equal(hash) {
		t.Fatal("the marker stays")
	}
	r.waitEvent(id, domain.AgentEventConfigFailed)
	if n := r.countEvents(id, domain.AgentEventConfigFailed); n != 1 {
		t.Fatalf("a repeat emits no event: %d config_failed events", n)
	}
}

func TestSecondRestartDuringApplyOfTheSameHashFails(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	b, m := restartOnNewConnection(t, r, a, id, hash, restartMsg)
	if m.RemoteConfig == nil {
		t.Fatal("the first report is offered once more")
	}
	// the supervisor applies the offer again and restarts a second time
	b.send(statusMsg(hash, rcsApplying, ""))
	b.mustRecv()
	_, m = restartOnNewConnection(t, r, b, id, hash, restartMsg)
	if m.RemoteConfig != nil {
		t.Fatal("the second failure is not offered again")
	}
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.Equal(hash) || ag.ConfigSyncState() != domain.ConfigSyncFailed {
		t.Fatalf("second failure: %+v / %s", ag.Assignment, ag.ConfigSyncState())
	}
}

func TestSecondRestartReportOnAnotherReplicaFails(t *testing.T) {
	pool := pgtest.NewPool(t)
	a := newRig(t, rigOpts{pool: pool, replica: "replica-a"})
	b := newRig(t, rigOpts{pool: pool, replica: "replica-b"})
	ca, id, hash := registerStaleApplying(t, a, "edge-1")

	cb, m := restartOnNewConnection(t, b, ca, id, hash, restartMsg)
	if m.RemoteConfig == nil || !restartRetryHash(a, id).Equal(hash) {
		t.Fatal("granted on replica b")
	}
	cb.send(statusMsg(hash, rcsApplying, ""))
	cb.mustRecv()
	_, m = restartOnNewConnection(t, a, cb, id, hash, restartMsg)
	if m.RemoteConfig != nil || !a.agent(id).Assignment.FailedConfigHash.Equal(hash) {
		t.Fatal("the second report on replica a marks the hash failed")
	}
}

// The cache of a pooled HTTP session is older than the status that another
// replica stored: the same report is a repeat, not a second failure.
func TestRestartReportOnAPooledSessionWithAnOldCacheIsARepeat(t *testing.T) {
	pool := pgtest.NewPool(t)
	a := newRig(t, rigOpts{pool: pool, replica: "replica-a"})
	b := newRig(t, rigOpts{pool: pool, replica: "replica-b"})
	ag, h1 := staleHTTPRegister(t, a, "http-agent")
	staleNoOffer(t, ag.report(b, rcsApplying, h1), "APPLYING reaches b")

	report := func(r *rig) *protobufs.ServerToAgent { return ag.poll(r, statusMsg(h1, rcsFailed, restartMsg)) }
	if m := report(a); m.RemoteConfig == nil {
		t.Fatal("the first report on a is offered once more")
	}
	// b still caches APPLYING
	report(b)
	report(a)
	st := a.agent(ag.id)
	if !st.Assignment.FailedConfigHash.IsZero() || !st.Assignment.RestartRetryConfigHash.Equal(h1) {
		t.Fatalf("the same report on another replica is a repeat: failed=%x", st.Assignment.FailedConfigHash)
	}
	a.waitEvent(ag.id, domain.AgentEventConfigFailed)
	if n := a.countEvents(ag.id, domain.AgentEventConfigFailed); n != 1 {
		t.Fatalf("one config_failed event: %d", n)
	}

	// a real second report, after the supervisor applied the offer again
	staleNoOffer(t, ag.report(b, rcsApplying, h1), "APPLYING")
	report(a)
	if !a.agent(ag.id).Assignment.FailedConfigHash.Equal(h1) {
		t.Fatal("a second failure that b stored as new fails")
	}
}

func TestOtherFailedMessagesFailAtOnce(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	a.send(statusMsg(hash, rcsFailed, "yaml: unmarshal errors"))
	if m := a.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("not offered")
	}
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.Equal(hash) || !ag.Assignment.RestartRetryConfigHash.IsZero() {
		t.Fatalf("failed at once, no budget used: %+v", ag.Assignment)
	}
}

func TestRestartReportForAnotherHashIsNotGranted(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, _ := registerStaleApplying(t, r, "edge-1")
	other := []byte("not the desired hash 0123456789")
	a.send(statusMsg(other, rcsFailed, restartMsg))
	a.mustRecv()
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.IsZero() || !ag.Assignment.RestartRetryConfigHash.IsZero() {
		t.Fatalf("only the desired hash gets the retry: %+v", ag.Assignment)
	}
}

func TestNewDesiredHashGetsANewRestartBudget(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	b, _ := restartOnNewConnection(t, r, a, id, hash, restartMsg)
	if !restartRetryHash(r, id).Equal(hash) {
		t.Fatal("granted")
	}

	h2 := newDesired(t, r, id, "service:\n  pipelines: {}\n# v2\n")
	got, _ := remoteBody(t, b.mustRecv())
	if string(got) != string(h2) {
		t.Fatal("the new hash is pushed")
	}
	if !restartRetryHash(r, id).IsZero() {
		t.Fatal("a new desired hash clears the marker")
	}
	b.send(statusMsg(h2, rcsApplying, ""))
	b.mustRecv()
	_, m := restartOnNewConnection(t, r, b, id, h2, restartMsg)
	if m.RemoteConfig == nil || !restartRetryHash(r, id).Equal(h2) || !r.agent(id).Assignment.FailedConfigHash.IsZero() {
		t.Fatal("a restart report for the new hash is granted again")
	}
}

func TestClearFailedConfigGivesAFreshRestartBudget(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	restartOnNewConnection(t, r, a, id, hash, restartMsg)
	if err := r.db.Agents().ClearFailedConfig(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if !restartRetryHash(r, id).IsZero() {
		t.Fatal("an explicit retry starts with a fresh budget")
	}
}

// busDelay is the time that the bus needs to tell the other replica that the row of an agent changed.
const busDelay = time.Second

// After a granted retry the pooled session of another replica re-reads the row: the APPLYING of the retry then reaches the store, and the
// second restart report is a second failure.
func TestSecondRestartAfterAPooledSessionHeldTheOldApplyingFails(t *testing.T) {
	pool := pgtest.NewPool(t)
	a := newRig(t, rigOpts{pool: pool, replica: "replica-a"})
	b := newRig(t, rigOpts{pool: pool, replica: "replica-b"})
	ag, h1 := staleHTTPRegister(t, a, "http-agent")
	staleNoOffer(t, ag.report(b, rcsApplying, h1), "APPLYING reaches b")

	report := func(r *rig) *protobufs.ServerToAgent { return ag.poll(r, statusMsg(h1, rcsFailed, restartMsg)) }
	if m := report(a); m.RemoteConfig == nil {
		t.Fatal("the first report on a is offered once more")
	}
	time.Sleep(busDelay)
	ag.report(b, rcsApplying, h1)
	if m := report(a); m.RemoteConfig != nil {
		t.Fatal("the second failure is not offered again")
	}
	if !a.agent(ag.id).Assignment.FailedConfigHash.Equal(h1) {
		t.Fatalf("the second restart during an apply of the same hash marks it failed: failed=%x", a.agent(ag.id).Assignment.FailedConfigHash)
	}
}

// A repeat of the report that reaches a pooled session with an older cache teaches it the failed marker that another replica stored.
func TestRepeatOnAPooledSessionLearnsTheFailedMarker(t *testing.T) {
	clk := newStaleClock()
	pool := pgtest.NewPool(t)
	a := staleRig(t, clk, staleAfter, rigOpts{pool: pool, replica: "replica-a"})
	b := staleRig(t, clk, staleAfter, rigOpts{pool: pool, replica: "replica-b"})
	ag, h1 := staleHTTPRegister(t, a, "http-agent")
	clk.Advance(2 * time.Second)
	staleNoOffer(t, ag.report(b, rcsApplying, h1), "APPLYING reaches b")

	// another replica stores the report and marks the hash failed
	ctx := context.Background()
	now := clk.Now()
	if err := a.db.Agents().SetRemoteConfigState(ctx, ag.id, domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: domain.Hash(h1), ErrorMessage: restartMsg, UpdatedAt: &now}); err != nil {
		t.Fatal(err)
	}
	if err := a.db.Agents().SetFailedConfig(ctx, ag.id, domain.Hash(h1)); err != nil {
		t.Fatal(err)
	}
	clk.Advance(2 * time.Second)
	if m := ag.poll(b, statusMsg(h1, rcsFailed, restartMsg)); m.RemoteConfig != nil {
		t.Fatalf("b offers the hash that is marked failed: %x", m.RemoteConfig.ConfigHash)
	}
	clk.Advance(2 * staleAfter)
	if m := ag.beat(b); m.RemoteConfig != nil {
		t.Fatalf("b offers the failed hash again with a heartbeat: %x", m.RemoteConfig.ConfigHash)
	}
}
