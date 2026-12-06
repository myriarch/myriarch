// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package rollout

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myriarch/myriarch/internal/brand"
	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/executor"
)

// Regression tests for the follow-up review of the gitops-pr executor: the
// rollback decides from Git, not from the version the agents report; abort and
// the end states record what the provider says about the requests; one
// rate-limit answer does not fail a wave.

type rateLimiter interface{ RateLimitNext(n int) }

func (p *prEnv) base() string {
	p.t.Helper()
	s, ok := p.d.File("main", p.file)
	require.True(p.t, ok)
	return s
}

func (p *prEnv) mergeRequest(i int) {
	p.t.Helper()
	p.d.Merge(p.d.Requests()[i].ID)
}

func (p *prEnv) requestStates() []string {
	var out []string
	for _, rq := range p.d.Requests() {
		out = append(out, rq.State)
	}
	return out
}

// A: the update request is merged, the agents have not reported the new
// version yet, then a rollback is requested. The base branch holds the new
// version, so the rollout is rolled back only when the rollback request is
// merged.
func TestGitOpsPRRollbackOfMergedChangeNotYetReported(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.steps(6)

		assert.Equal(t, domain.RolloutRollingBack, p.rollout(r.ID).Status, "Git still holds the new version")
		assert.Contains(t, p.base(), "0.162.0")
		reqs := p.d.Requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, brand.GitOpsPRBranchPrefix+r.ID.String()+"/wave-1-rollback", reqs[1].Head)
		assert.Equal(t, "open", reqs[1].State)

		p.mergeRequest(1)
		p.poll()
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutRolledBack }))
		assert.Contains(t, p.base(), "0.161.0")
		assert.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetRolledBack])
		assert.Equal(t, []string{"merged", "merged"}, p.requestStates())
	})
}

// A rollback request is polled while the rollout rolls back: its merge is
// recorded and audited.
func TestGitOpsPRRollbackRequestIsPolled(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.steps(2)
		p.mergeRequest(1)
		p.poll()
		for _, cr := range p.changeRequests(r.ID) {
			require.NotNil(t, cr)
			assert.True(t, cr.Rollback)
			assert.Equal(t, domain.ChangeRequestMerged, cr.State)
			assert.NotEmpty(t, cr.MergeCommit)
		}
		assert.Len(t, p.audit("rollout.change_request.merged"), 2, "the update request and the rollback request")
	})
}

// B: merged, timed out, retry-failed (the progress is cleared), then a
// rollback. Git holds the new version, so a rollback request is needed.
func TestGitOpsPRRollbackAfterRetryFailedOpensRollbackRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		p.clk.Advance(6 * time.Minute) // beyond the apply timeout
		p.step()
		require.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetFailed])
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRetryFailed, 0, "", operator)
		require.NoError(t, err)
		p.step()
		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.steps(6)

		assert.Equal(t, domain.RolloutRollingBack, p.rollout(r.ID).Status)
		assert.Contains(t, p.base(), "0.162.0")
		reqs := p.d.Requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, "open", reqs[1].State)
		assert.Contains(t, reqs[1].Head, "-rollback")

		p.mergeRequest(1)
		p.poll()
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutRolledBack }))
		assert.Contains(t, p.base(), "0.161.0")
	})
}

// C: a rate-limit answer while Start runs holds the wave back; it does not fail
// the targets or the rollout.
func TestGitOpsPRRateLimitDuringStartRetriesLater(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		p.setPolicy("p", spec(allWave()))
		p.addFleet("f", func(f *domain.Fleet) {
			f.Collector = domain.CollectorSpec{Version: "0.162.0"}
			f.Update = domain.UpdateSpec{Executor: domain.ExecutorGitOpsPR, ExecutorRef: "pr"}
		})
		p.ids = p.addAgents(2, "f", inSync())
		p.publishSnapshot()
		p.plan()
		p.d.(rateLimiter).RateLimitNext(1)
		p.step()
		r := p.only()

		assert.Equal(t, domain.RolloutRunning, p.rollout(r.ID).Status)
		for _, tg := range p.targets(r.ID) {
			assert.NotEqual(t, domain.TargetFailed, tg.Status, tg.LastError)
			assert.Empty(t, tg.LastError)
		}
		assert.Empty(t, p.d.Requests())

		// the answer asked for 120 s: nothing is called before that
		p.steps(3)
		assert.Empty(t, p.d.Requests())
		require.True(t, p.runUntil(40, func() bool { return len(p.d.Requests()) == 1 }))
		assert.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetInProgress])
	})
}

// D: the rollback request is never merged, the rollback times out and the
// rollout fails; the rollback request is closed at that end state, and an
// abort closes one that is still open.
func TestGitOpsPRFailedRollbackClosesRollbackRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		p.report("0.162.0")
		p.step()
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.step()
		require.Len(t, p.d.Requests(), 2)
		assert.Equal(t, "open", p.d.Requests()[1].State, "the request stays open while the rollback runs")

		p.clk.Advance(31 * time.Minute)
		p.steps(2)
		assert.Equal(t, domain.RolloutFailed, p.rollout(r.ID).Status)
		assert.Equal(t, []string{"merged", "closed"}, p.requestStates())
		assert.NotContains(t, p.d.Branches(), p.d.Requests()[1].Head)

		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)
		assert.Equal(t, []string{"merged", "closed"}, p.requestStates())
	})
}

// An abort closes a rollback request that is still open.
func TestGitOpsPRAbortClosesOpenRollbackRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		// the rollout fails before the rollback does: pause, then fail by timeout
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.step()
		require.Len(t, p.d.Requests(), 2)
		// the engine cannot close at the end of the rollback (rate limit), the
		// operator aborts afterwards
		p.d.(rateLimiter).RateLimitNext(100000)
		p.clk.Advance(31 * time.Minute)
		p.steps(2)
		p.d.(rateLimiter).RateLimitNext(0)
		require.Equal(t, domain.RolloutFailed, p.rollout(r.ID).Status)
		assert.Equal(t, "open", p.d.Requests()[1].State)
		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)
		assert.Equal(t, "closed", p.d.Requests()[1].State)
	})
}

// E: closing fails during a rollback. The rollout is not rolled back while the
// update request may still be open; it ends when the request is closed.
func TestGitOpsPRRollbackWaitsForTheCloseOfTheUpdateRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.d.(rateLimiter).RateLimitNext(100000)
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.steps(4)
		assert.Equal(t, domain.RolloutRollingBack, p.rollout(r.ID).Status)
		assert.Equal(t, "open", p.d.Requests()[0].State)

		p.d.(rateLimiter).RateLimitNext(0)
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutRolledBack }))
		assert.Equal(t, "closed", p.d.Requests()[0].State)
		assert.Len(t, p.d.Requests(), 1, "nothing was merged: no rollback request")
	})
}

// F: after an abort the target shows the state of the request as the provider
// has it.
func TestGitOpsPRAbortRecordsClosedState(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)
		p.steps(2)
		for _, tg := range p.targets(r.ID) {
			assert.Equal(t, domain.TargetCancelled, tg.Status)
			require.NotNil(t, tg.Progress)
			require.NotNil(t, tg.Progress.ChangeRequest)
			assert.Equal(t, domain.ChangeRequestClosed, tg.Progress.ChangeRequest.State)
			assert.NotContains(t, tg.Progress.Steps[1].Detail, "waiting for merge")
		}
	})
}

// G: a merge that the server first sees when it closes the requests is
// recorded and audited, also on abort.
func TestGitOpsPRAbortRecordsMergeSeenByTheClose(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0) // within the 30 s cache, not polled yet
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)

		merged := p.audit("rollout.change_request.merged")
		require.Len(t, merged, 1)
		assert.Equal(t, p.d.Requests()[0].MergeCommit, merged[0].Details["mergeCommit"])
		assert.Empty(t, p.audit("rollout.change_request.closed"))
		for _, cr := range p.changeRequests(r.ID) {
			require.NotNil(t, cr)
			assert.Equal(t, domain.ChangeRequestMerged, cr.State)
			assert.Equal(t, p.d.Requests()[0].MergeCommit, cr.MergeCommit)
		}
	})
}

// The same for the end of a rollback: a merge first seen while closing is
// audited.
func TestGitOpsPRRollbackAuditsMergeSeenByTheClose(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.step()
		assert.Len(t, p.audit("rollout.change_request.merged"), 1)
		assert.Len(t, p.d.Requests(), 2, "the merge makes a rollback request necessary")
	})
}

// slowCloser delays CloseRequests beyond the wait of the engine.
type slowCloser struct {
	executor.Executor
	rt    executor.RequestTracker
	rc    executor.RequestCloser
	delay time.Duration
	calls atomic.Int32
}

func (s *slowCloser) RequestStates(ctx context.Context, r executor.StatusRequest) (map[string]executor.RequestState, error) {
	return s.rt.RequestStates(ctx, r)
}

func (s *slowCloser) CloseRequests(ctx context.Context, r executor.CancelRequest) ([]executor.RequestState, error) {
	s.calls.Add(1)
	time.Sleep(s.delay)
	return s.rc.CloseRequests(ctx, r)
}

// A close that takes longer than the engine waits is applied when it ends: a
// terminal rollout gets no later tick.
func TestGitOpsPRLateCloseResultIsApplied(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		real, ok := p.eng.deps.Executors.Get(domain.ExecutorGitOpsPR)
		require.True(t, ok)
		slow := &slowCloser{Executor: real, rt: real.(executor.RequestTracker), rc: real.(executor.RequestCloser), delay: 300 * time.Millisecond}
		p.eng.deps.Executors = executor.MapRegistry{domain.ExecutorGitOpsPR: slow}

		r := p.start(spec(allWave()))
		// The engine waits less than the close takes, so the abort returns before the close ends. The short wait is set
		// only now: the tick of the start waits for the request to open, which can take more than 20 ms on a busy machine.
		p.eng.execWait = 20 * time.Millisecond
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			for _, cr := range p.changeRequests(r.ID) {
				if cr == nil || cr.State != domain.ChangeRequestClosed {
					return false
				}
			}
			return true
		}, 30*time.Second, 20*time.Millisecond) // the close is slow by design (300 ms); the bound only caps a hung run on a loaded machine
		assert.Equal(t, "closed", p.d.Requests()[0].State)
	})
}

// retry-failed drops the failed state of a target but keeps its change request,
// so a rollback or an abort before the restart still sees the request.
func TestGitOpsPRRollbackAfterRetryFailedBeforeRestartClosesOpenRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.clk.Advance(6 * time.Minute) // beyond the apply timeout
		p.step()
		require.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetFailed])
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRetryFailed, 0, "", operator)
		require.NoError(t, err)
		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutRolledBack }))

		assert.Equal(t, []string{"closed"}, p.requestStates(), "the update request must not stay open")
		assert.Len(t, p.audit("rollout.change_request.closed"), 1)
		assert.Contains(t, p.base(), "0.161.0")
	})
}

func TestGitOpsPRRollbackAfterRetryFailedBeforeRestartRevertsMergedChange(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.mergeRequest(0)
		p.poll()
		p.clk.Advance(6 * time.Minute)
		p.step()
		require.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetFailed])
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRetryFailed, 0, "", operator)
		require.NoError(t, err)
		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionRollback, 0, "bad", operator)
		require.NoError(t, err)
		p.steps(6)

		assert.Equal(t, domain.RolloutRollingBack, p.rollout(r.ID).Status, "Git still holds the new version")
		reqs := p.d.Requests()
		require.Len(t, reqs, 2)
		assert.Contains(t, reqs[1].Head, "-rollback")
		assert.Equal(t, "open", reqs[1].State)

		p.mergeRequest(1)
		p.poll()
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutRolledBack }))
		assert.Contains(t, p.base(), "0.161.0")
	})
}

func TestGitOpsPRAbortAfterRetryFailedClosesOpenRequest(t *testing.T) {
	eachPRProvider(t, func(t *testing.T, p *prEnv) {
		r := p.start(spec(allWave()))
		p.clk.Advance(6 * time.Minute)
		p.step()
		require.Equal(t, 2, p.targetStatus(r.ID)[domain.TargetFailed])
		_, err := p.eng.Action(p.ctx, r.ID, domain.ActionRetryFailed, 0, "", operator)
		require.NoError(t, err)
		_, err = p.eng.Action(p.ctx, r.ID, domain.ActionAbort, 0, "stop", operator)
		require.NoError(t, err)
		require.True(t, p.runUntil(20, func() bool { return p.rollout(r.ID).Status == domain.RolloutAborted }))

		assert.Equal(t, []string{"closed"}, p.requestStates())
	})
}
