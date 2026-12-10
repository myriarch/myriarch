// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package opamp_test

import (
	"context"
	"testing"
	"time"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/testutil/pgtest"
)

// crashMsg is what a supervisor reports when the collector exits while the apply
// timer runs (docs/design/upstream-notes.md, "Remote configuration handling").
const crashMsg = "Agent exited unexpectedly with exit code -1 while applying configuration\nCollector log tail:\nError: cannot start pipelines"

// clearedEvents waits until n config_applied events with failedHashCleared exist
// and returns how many there are after a short settle time.
func clearedEvents(t *testing.T, r *rig, id domain.AgentID, n int) int {
	t.Helper()
	count := func() int {
		evs, err := r.db.Agents().ListEvents(context.Background(), id, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		c := 0
		for _, e := range evs {
			if e.Type == domain.AgentEventConfigApplied && e.Details["failedHashCleared"] == true {
				c++
			}
		}
		return c
	}
	if n > 0 {
		eventually(t, "the config_applied event of the clear", 5*time.Second, func() bool { return count() >= n })
	}
	time.Sleep(200 * time.Millisecond)
	return count()
}

func expectCleared(t *testing.T, r *rig, id domain.AgentID, hash []byte) {
	t.Helper()
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.IsZero() || ag.ConfigSyncState() != domain.ConfigSyncInSync {
		t.Fatalf("the marker is cleared and the agent in sync: failed=%x sync=%s", ag.Assignment.FailedConfigHash, ag.ConfigSyncState())
	}
	if ag.RemoteConfig.Status != domain.RemoteConfigApplied || !ag.RemoteConfig.LastHash.Equal(hash) {
		t.Fatalf("stored status: %+v", ag.RemoteConfig)
	}
}

func expectMarked(t *testing.T, r *rig, id domain.AgentID, hash []byte) {
	t.Helper()
	ag := r.agent(id)
	if !ag.Assignment.FailedConfigHash.Equal(hash) || ag.ConfigSyncState() != domain.ConfigSyncFailed {
		t.Fatalf("the hash is marked failed: failed=%x sync=%s", ag.Assignment.FailedConfigHash, ag.ConfigSyncState())
	}
}

func TestCrashDuringApplyThenAppliedEndsTheFailedMarker(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerApplied(t, r, "edge-1")

	b, m := staleRestart(t, r, a, id, "edge-1", rcsApplied, hash)
	if m.RemoteConfig != nil {
		t.Fatal("no offer after the restart")
	}
	b.send(statusMsg(hash, rcsFailed, crashMsg))
	if m := b.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("a failed hash is not offered")
	}
	expectMarked(t, r, id, hash)
	r.waitEvent(id, domain.AgentEventConfigFailed)

	c, m := restartOnNewConnection(t, r, b, id, hash, crashMsg)
	if m.RemoteConfig != nil {
		t.Fatal("no offer for the repeated FAILED")
	}
	expectMarked(t, r, id, hash)

	c.send(statusMsg(hash, rcsApplied, ""))
	if m := c.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("nothing is offered when APPLIED ends the marker")
	}
	expectCleared(t, r, id, hash)
	if n := clearedEvents(t, r, id, 1); n != 1 {
		t.Fatalf("%d clear events, want 1", n)
	}

	for i := 0; i < 3; i++ {
		staleExpectNoOffer(t, c, "heartbeat")
	}
	if err := r.ctl.DesiredStateChanged(context.Background(), []domain.AgentID{id}); err != nil {
		t.Fatal(err)
	}
	c.expectSilence(500 * time.Millisecond)

	c.send(staleFullState(id, "edge-1", rcsApplied, hash))
	if m := c.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("no offer after the full state")
	}
	if n := clearedEvents(t, r, id, 1); n != 1 {
		t.Fatalf("%d clear events after the repeat, want 1", n)
	}
}

func TestFailedAgainAfterTheMarkerEndedIsMarkedAtOnce(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerApplied(t, r, "edge-1")
	a.send(statusMsg(hash, rcsFailed, crashMsg))
	a.mustRecv()
	expectMarked(t, r, id, hash)
	a.send(statusMsg(hash, rcsApplied, ""))
	a.mustRecv()
	expectCleared(t, r, id, hash)

	a.send(statusMsg(hash, rcsFailed, crashMsg))
	if m := a.mustRecv(); m.RemoteConfig != nil {
		t.Fatal("a failed hash is not offered")
	}
	expectMarked(t, r, id, hash)

	for i := 0; i < 3; i++ {
		staleExpectNoOffer(t, a, "heartbeat")
	}
	if err := r.ctl.DesiredStateChanged(context.Background(), []domain.AgentID{id}); err != nil {
		t.Fatal(err)
	}
	a.expectSilence(500 * time.Millisecond)
	b, m := restartOnNewConnection(t, r, a, id, hash, crashMsg)
	if m.RemoteConfig != nil {
		t.Fatal("no offer for the repeated FAILED")
	}
	expectMarked(t, r, id, hash)
	_ = b
	eventually(t, "two config_failed events", 5*time.Second, func() bool { return r.countEvents(id, domain.AgentEventConfigFailed) >= 2 })
}

func TestReconnectEndsAFailedMarkerOfAnAppliedConfig(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerApplied(t, r, "edge-1")
	// the row that a server of v0.4.x leaves: no notification
	if err := r.db.Agents().SetFailedConfig(context.Background(), id, domain.Hash(hash)); err != nil {
		t.Fatal(err)
	}
	_, m := staleRestart(t, r, a, id, "edge-1", rcsApplied, hash)
	if m.RemoteConfig != nil {
		t.Fatal("no offer")
	}
	expectCleared(t, r, id, hash)
	if n := clearedEvents(t, r, id, 1); n != 1 {
		t.Fatalf("%d clear events, want 1", n)
	}
}

func TestAppliedOnAPooledSessionThatMissedTheMarkerEndsIt(t *testing.T) {
	pool := pgtest.NewPool(t)
	a := newRig(t, rigOpts{pool: pool, replica: "replica-a"})
	b := newRig(t, rigOpts{pool: pool, replica: "replica-b"})
	ag, h1 := staleHTTPRegister(t, a, "http-agent")
	staleNoOffer(t, ag.report(b, rcsApplying, h1), "APPLYING reaches b")

	ctx := context.Background()
	now := time.Now()
	if err := a.db.Agents().SetRemoteConfigState(ctx, ag.id, domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: domain.Hash(h1), ErrorMessage: crashMsg, UpdatedAt: &now}); err != nil {
		t.Fatal(err)
	}
	if err := a.db.Agents().SetFailedConfig(ctx, ag.id, domain.Hash(h1)); err != nil {
		t.Fatal(err)
	}
	staleNoOffer(t, ag.report(b, rcsApplied, h1), "APPLIED reaches b")
	expectCleared(t, b, ag.id, h1)
}

func TestReplicasLearnTheFailedMarkerAndItsEnd(t *testing.T) {
	pool := pgtest.NewPool(t)
	a := newRig(t, rigOpts{pool: pool, replica: "replica-a"})
	b := newRig(t, rigOpts{pool: pool, replica: "replica-b"})
	ag, h1 := staleHTTPRegister(t, a, "http-agent")
	staleNoOffer(t, ag.report(a, rcsApplied, h1), "APPLIED reaches a")
	staleNoOffer(t, ag.beat(b), "heartbeat reaches b")

	staleNoOffer(t, ag.poll(a, statusMsg(h1, rcsFailed, crashMsg)), "the crash reaches a")
	expectMarked(t, a, ag.id, h1)
	time.Sleep(busDelay)
	// a uses up the stale flag that its own marker set, so that only a notice
	// from b can make a read the row again.
	staleNoOffer(t, ag.beat(a), "heartbeat reaches a")

	staleNoOffer(t, ag.report(b, rcsApplied, h1), "APPLIED reaches b")
	expectCleared(t, b, ag.id, h1)
	time.Sleep(busDelay)

	staleNoOffer(t, ag.poll(a, statusMsg(h1, rcsFailed, crashMsg)), "the crash reaches a again")
	expectMarked(t, a, ag.id, h1)
}

func TestAppliedKeepsTheRestartRetryBudget(t *testing.T) {
	r := newRig(t, rigOpts{})
	a, id, hash := registerStaleApplying(t, r, "edge-1")
	b, m := restartOnNewConnection(t, r, a, id, hash, restartMsg)
	if m.RemoteConfig == nil {
		t.Fatal("the first restart report is offered once more")
	}
	b.send(statusMsg(hash, rcsApplying, ""))
	b.mustRecv()
	c, m := restartOnNewConnection(t, r, b, id, hash, restartMsg)
	if m.RemoteConfig != nil {
		t.Fatal("the second restart report is not offered")
	}
	expectMarked(t, r, id, hash)
	c.send(statusMsg(hash, rcsApplied, ""))
	c.mustRecv()
	expectCleared(t, r, id, hash)
	if !restartRetryHash(r, id).Equal(hash) {
		t.Fatal("the budget survives the clear")
	}
	c.send(statusMsg(hash, rcsApplying, ""))
	c.mustRecv()
	_, m = restartOnNewConnection(t, r, c, id, hash, restartMsg)
	if m.RemoteConfig != nil {
		t.Fatal("the exhausted budget marks the hash at once, nothing is offered")
	}
	expectMarked(t, r, id, hash)
}
