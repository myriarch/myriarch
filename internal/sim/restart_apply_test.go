// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package sim

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/assert"
)

// interruptedApply starts an apply of h2 after h1 was applied, holds it and
// restarts the agent while it is in flight.
func interruptedApply(t *testing.T, f *fakeMyriarchd, r *runningSim) *CollectorAgent {
	t.Helper()
	waitAllConnected(t, r, 20*time.Second)
	c := r.Collectors()[0]
	f.pushConfig("a: b\n", []byte("h1"))
	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLYING, []byte("h1"))
	}, "h1 is being applied")
	finishApplyNow(c, []byte("h1"), []byte("a: b\n"))
	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLIED, []byte("h1"))
	}, "h1 is applied")

	f.pushConfig("a: c\n", []byte("h2"))
	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLYING, []byte("h2"))
	}, "h2 is being applied")
	c.goOffline(context.Background(), 50*time.Millisecond)
	eventually(t, 10*time.Second, func() bool {
		st := r.Stats()
		return c.State().Connected && st.ConnectedUpdaters == st.Updaters
	}, "reconnected")
	return c
}

// With failApplyOnRestart the restarted supervisor reports the interrupted apply as FAILED with the hash and the
// upstream message; an offer of the hash afterwards ends APPLIED.
func TestSimRestartDuringApplyFailsTheApplyOfSupervisor0166(t *testing.T) {
	f := newFakeMyriarchd(t)
	r := startSim(t, f, 2, fastProfile(t, func(p *Profile) { holdApplies(p); p.Behavior.FailApplyOnRestart = true }), nil)
	c := interruptedApply(t, f, r)

	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_FAILED, []byte("h2"))
	}, "the interrupted apply is reported as FAILED for its hash")
	f.with(c.uid, func(a *fakeAgent) {
		assert.Equal(t, "Remote configuration application was interrupted by a Supervisor restart", a.rcStatus.ErrorMessage)
	})

	// the server offers the hash once more
	f.pushConfig("a: c\n", []byte("h2"))
	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLYING, []byte("h2"))
	}, "h2 is applied again")
	finishApplyNow(c, []byte("h2"), []byte("a: c\n"))
	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLIED, []byte("h2"))
	}, "the retry ends APPLIED")
}

// Without the key the new process reports the config it runs, as before.
func TestSimRestartDuringApplyWithoutTheKeyReportsTheRunningConfig(t *testing.T) {
	f := newFakeMyriarchd(t)
	r := startSim(t, f, 2, fastProfile(t, holdApplies), nil)
	c := interruptedApply(t, f, r)

	eventually(t, 10*time.Second, func() bool {
		return f.reportedStatus(c.uid, protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLIED, []byte("h1"))
	}, "the new process reports the config it runs")
	f.with(c.uid, func(a *fakeAgent) {
		assert.False(t, a.rcStatus != nil && a.rcStatus.Status == protobufs.RemoteConfigStatuses_RemoteConfigStatuses_FAILED && bytes.Equal(a.rcStatus.LastRemoteConfigHash, []byte("h2")))
	})
}

func TestSimFailApplyOnRestartIsOffByDefault(t *testing.T) {
	assert.False(t, DefaultBehavior().FailApplyOnRestart)
}
