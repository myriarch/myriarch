// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package rollout

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/domain"
)

// restartRetryEnv leaves the first agent without an answer and returns the
// state of its target once it is in progress.
func restartRetryEnv(t *testing.T) (*env, domain.AgentID, *domain.Rollout) {
	e, ids := thresholdEnv(t, nil)
	id := ids[0]
	e.noApply[id] = true
	r := e.only()
	require.True(t, e.runUntil(30, func() bool { return e.targetOf(r.ID, id).Status == domain.TargetInProgress }))
	return e, id, e.rollout(r.ID)
}

// reportRestart makes the agent report the FAILED of a supervisor restart during
// the apply, as the OpAMP layer stores it.
func (e *env) reportRestart(id domain.AgentID, mark func(a *domain.Agent)) {
	e.st.UpdateAgent(id, func(a *domain.Agent) {
		t := e.clk.Now()
		a.RemoteConfig = domain.RemoteConfigState{Status: domain.RemoteConfigFailed, LastHash: newHash, ErrorMessage: "Remote configuration application was interrupted by a Supervisor restart", UpdatedAt: &t}
		mark(a)
	})
}

// The granted FAILED of a supervisor restart during an apply does not fail the
// target: it waits for the second report, APPLIED or the apply timeout.
func TestGrantedRestartReportDoesNotFailTheTarget(t *testing.T) {
	e, id, r := restartRetryEnv(t)
	e.reportRestart(id, func(a *domain.Agent) { a.Assignment.RestartRetryConfigHash = newHash })
	e.steps(6)
	assert.Equal(t, domain.TargetInProgress, e.targetOf(r.ID, id).Status)

	// the supervisor applies the offer again
	e.noApply[id] = false
	require.True(t, e.runUntil(30, func() bool { return e.targetOf(r.ID, id).Status == domain.TargetSucceeded }),
		"status %s", e.targetOf(r.ID, id).Status)
}

func TestRestartReportWithTheFailedMarkerFailsTheTarget(t *testing.T) {
	e, id, r := restartRetryEnv(t)
	e.reportRestart(id, func(a *domain.Agent) {
		a.Assignment.RestartRetryConfigHash = newHash
		a.Assignment.FailedConfigHash = newHash
	})
	e.step()
	got := e.targetOf(r.ID, id)
	assert.Equal(t, domain.TargetFailed, got.Status)
	assert.Contains(t, got.LastError, "agent rejected the configuration")
}

func TestFailedWithoutTheRetryMarkerFailsTheTarget(t *testing.T) {
	e, id, r := restartRetryEnv(t)
	e.reportRestart(id, func(a *domain.Agent) {})
	e.step()
	assert.Equal(t, domain.TargetFailed, e.targetOf(r.ID, id).Status)
}
