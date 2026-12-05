// Copyright The Myriarch Authors
// SPDX-License-Identifier: Apache-2.0

package rollout

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/myriarch/myriarch/internal/domain"
	"github.com/myriarch/myriarch/internal/executor"
	"github.com/myriarch/myriarch/internal/store"
)

// Pull and merge requests of the gitops-pr executor (ADR-0052). The executor
// hands the update over as a request; the engine follows the state of the
// request (pollRequests) and closes open requests when the rollout ends or is
// withdrawn. A merged request never marks a target as done: that stays the job
// of evalVersion (the reported version plus the health wait).

// requestPollTimeout bounds one RequestStates call of a tick.
const requestPollTimeout = 10 * time.Second

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// requestProvider returns the provider named by the reference of a request.
func requestProvider(ref string) string {
	if strings.HasPrefix(ref, domain.ChangeRequestRefGitLab) {
		return "gitlab"
	}
	return "github"
}

// requestNoun is "pull request" for GitHub and "merge request" for GitLab.
func requestNoun(ref string) string {
	if requestProvider(ref) == "gitlab" {
		return "merge request"
	}
	return "pull request"
}

// openChange returns the open request of a target (an update request, or a
// rollback request): nil if there is none or its state is not open.
func openChange(t *domain.RolloutTarget) *domain.ChangeRequest {
	if t.Progress == nil {
		return nil
	}
	if cr := t.Progress.ChangeRequest; cr != nil && cr.State == domain.ChangeRequestOpen {
		return cr
	}
	return nil
}

// requestExecutor reports that the executor of the rollout hands updates over
// as requests. For such executors Git is the source of truth: the rollback
// decides from the base branch (the executor reports that nothing is to be
// reverted) and from the state of the requests, not from the version that the
// agents report.
func (rc *runCtx) requestExecutor() bool {
	if rc.r.Kind != domain.RolloutKindVersion {
		return false
	}
	ex, ok := rc.e.deps.Executors.Get(rc.r.Executor)
	if !ok {
		return false
	}
	_, ok = ex.(executor.RequestCloser)
	return ok
}

// setChangeRequest stores the request of a target with its progress.
func (rc *runCtx) setChangeRequest(i int, cr domain.ChangeRequest) {
	t := &rc.targets[i]
	var p domain.TargetProgress
	if t.Progress != nil {
		p = *t.Progress
	}
	p.ChangeRequest = &cr
	t.Progress = &p
	rc.dirty[i] = struct{}{}
	rc.touched = true
}

// recordRequest notes the request an executor result names for target i (an
// update request, or a rollback request when rollback is set). It audits each
// new reference once.
func (rc *runCtx) recordRequest(i int, res executor.TargetResult, rollback bool, seen map[string]bool) {
	if !domain.IsChangeRequestRef(res.ExternalRef) {
		return
	}
	t := &rc.targets[i]
	rc.setChangeRequest(i, domain.ChangeRequest{
		Provider: requestProvider(res.ExternalRef), Ref: res.ExternalRef, URL: res.ExternalURL,
		State: domain.ChangeRequestOpen, Rollback: rollback,
	})
	if seen[res.ExternalRef] {
		return
	}
	seen[res.ExternalRef] = true
	rc.e.auditSystem(rc.ctx, "rollout.change_request.opened", rc.r, map[string]any{
		"ref": res.ExternalRef, "url": res.ExternalURL, "wave": t.Wave, "rollback": rollback,
	})
}

// trackedRef returns the reference of the request of target t that pollRequests
// follows: the rollback request while the rollout rolls back, otherwise the
// request of an in-progress target. It is empty if there is none to follow.
func trackedRef(t *domain.RolloutTarget, rollback bool) string {
	var cr *domain.ChangeRequest
	if t.Progress != nil {
		cr = t.Progress.ChangeRequest
	}
	if rollback {
		if cr != nil && cr.Rollback && cr.State == domain.ChangeRequestOpen {
			return cr.Ref
		}
		return ""
	}
	if t.Status != domain.TargetInProgress || !domain.IsChangeRequestRef(t.ExecutorRef) {
		return ""
	}
	if cr != nil && cr.State != domain.ChangeRequestOpen {
		return ""
	}
	return t.ExecutorRef
}

// pollRequests asks the executor for the state of the requests of in-flight
// targets (the executor throttles itself) and applies it: a merge is recorded,
// a request closed without merge fails its targets. While a rollout rolls back
// (rollback is set) it follows the rollback requests instead.
func (rc *runCtx) pollRequests(rollback bool) {
	r := rc.r
	if r.Kind != domain.RolloutKindVersion {
		return
	}
	ex, ok := rc.e.deps.Executors.Get(r.Executor)
	if !ok {
		return
	}
	tr, ok := ex.(executor.RequestTracker)
	if !ok {
		return
	}
	var refs []string
	seen := map[string]bool{}
	for i := range rc.targets {
		ref := trackedRef(&rc.targets[i], rollback)
		if ref != "" && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return
	}
	spec, def := rc.e.updateSpec(rc.ctx, r)
	// Bounded like every executor call: a slow provider API must not hold the tick.
	var (
		mu     sync.Mutex
		states map[string]executor.RequestState
	)
	rc.e.bestEffort(rc.ctx, func(cctx context.Context) {
		cctx, cancel := context.WithTimeout(cctx, requestPollTimeout)
		defer cancel()
		got, err := tr.RequestStates(cctx, executor.StatusRequest{RolloutID: r.ID, Refs: refs, Spec: spec, Definition: def})
		if err != nil {
			rc.e.log.Warn("checking the requests of the rollout failed", "rollout_id", r.ID, "executor", r.Executor, "error", err)
		}
		mu.Lock()
		states = got
		mu.Unlock()
	})
	mu.Lock()
	states = maps.Clone(states)
	mu.Unlock()
	audited := map[string]bool{}
	for i := range rc.targets {
		t := &rc.targets[i]
		ref := trackedRef(t, rollback)
		if ref == "" {
			continue
		}
		st, ok := states[ref]
		if !ok {
			continue
		}
		var prev domain.ChangeRequest
		if t.Progress != nil && t.Progress.ChangeRequest != nil {
			prev = *t.Progress.ChangeRequest
		}
		if prev.State != "" && prev.State != domain.ChangeRequestOpen {
			continue
		}
		cr := domain.ChangeRequest{
			Provider: requestProvider(st.Ref), Ref: st.Ref, URL: st.URL, State: st.State, MergeCommit: st.MergeCommit, Rollback: prev.Rollback,
		}
		if cr == prev {
			continue
		}
		rc.setChangeRequest(i, cr)
		switch st.State {
		case domain.ChangeRequestMerged:
			if !audited[st.Ref] {
				audited[st.Ref] = true
				rc.e.auditSystem(rc.ctx, "rollout.change_request.merged", r, map[string]any{"ref": st.Ref, "url": st.URL, "mergeCommit": st.MergeCommit, "rollback": cr.Rollback})
			}
			rc.refreshProgress(i)
		case domain.ChangeRequestClosed:
			if !audited[st.Ref] {
				audited[st.Ref] = true
				rc.e.auditSystem(rc.ctx, "rollout.change_request.closed", r, map[string]any{"ref": st.Ref, "url": st.URL, "reason": "closed without merge", "rollback": cr.Rollback})
			}
			rc.setTarget(i, domain.TargetFailed, fmt.Sprintf("%s %s was closed without merge", requestNoun(st.Ref), st.Ref))
		default:
			rc.refreshProgress(i)
		}
	}
}

// closeOpenRequests closes the open requests of all targets (best effort) when
// the rollout ends or is rolled back, and records that in the targets so that
// later ticks do not close them again. Rollback requests are closed only if
// withRollback is set: while a rollout rolls back they are the way to revert
// Git and stay open.
func (rc *runCtx) closeOpenRequests(reason string, withRollback bool) {
	if !rc.requestExecutor() {
		return
	}
	open := func(t *domain.RolloutTarget) *domain.ChangeRequest {
		if cr := openChange(t); cr != nil && (withRollback || !cr.Rollback) {
			return cr
		}
		return nil
	}
	refs := map[domain.AgentID]string{}
	for i := range rc.targets {
		if cr := open(&rc.targets[i]); cr != nil {
			refs[rc.targets[i].AgentID] = cr.Ref
		}
	}
	if len(refs) == 0 {
		return
	}
	out := rc.e.closeRequests(rc.ctx, rc.r, refs, reason)
	if out == nil {
		return // the call is still running: the next tick tries again
	}
	for i := range rc.targets {
		cr := open(&rc.targets[i])
		if cr == nil {
			continue
		}
		if _, ok := refs[rc.targets[i].AgentID]; !ok {
			continue
		}
		// Take the state the executor observed. A request it could not check
		// stays open here, so that a later tick tries again.
		st, ok := out.states[cr.Ref]
		if !ok || st.State == domain.ChangeRequestOpen {
			continue
		}
		next := *cr
		next.State, next.MergeCommit = st.State, st.MergeCommit
		rc.setChangeRequest(i, next)
		rc.refreshProgress(i)
	}
}

// requestsOpen reports that a target still has a request whose state is open
// (or could not be checked).
func (rc *runCtx) requestsOpen() bool {
	for i := range rc.targets {
		if openChange(&rc.targets[i]) != nil {
			return true
		}
	}
	return false
}

// closeOutcome is the result of a closeRequests call.
type closeOutcome struct {
	states map[string]executor.RequestState // observed state of the requests that were checked
}

// closeRequests closes the open requests named by refs through the executor
// (best effort, bounded like every executor call) and audits each request that
// it closed or found merged. The outcome holds the observed state of every
// request the executor could check, also when the call failed for others. It
// returns nil if the executor cannot close requests or the call did not finish
// in time; a call that finishes later applies its outcome to the targets itself
// (applyCloseOutcome), because the rollout may be at its end and get no later
// tick. While such a call runs, no second one is started for the rollout.
func (e *Engine) closeRequests(ctx context.Context, r *domain.Rollout, refs map[domain.AgentID]string, reason string) *closeOutcome {
	ex, ok := e.deps.Executors.Get(r.Executor)
	if !ok {
		return nil
	}
	rcl, ok := ex.(executor.RequestCloser)
	if !ok {
		return nil
	}
	e.dmu.Lock()
	if e.closing[r.ID] {
		e.dmu.Unlock()
		return nil
	}
	e.closing[r.ID] = true
	e.dmu.Unlock()
	spec, def := e.updateSpec(ctx, r)
	ids := make([]domain.AgentID, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	req := executor.CancelRequest{RolloutID: r.ID, AgentIDs: ids, Refs: refs, Spec: spec, Definition: def}
	var (
		mu        sync.Mutex
		out       *closeOutcome
		abandoned bool
	)
	e.bestEffort(ctx, func(cctx context.Context) {
		defer func() {
			e.dmu.Lock()
			delete(e.closing, r.ID)
			e.dmu.Unlock()
		}()
		closed, err := rcl.CloseRequests(cctx, req)
		o := &closeOutcome{states: map[string]executor.RequestState{}}
		for _, c := range closed {
			o.states[c.Ref] = c
			switch {
			case c.Closed:
				e.auditSystem(cctx, "rollout.change_request.closed", r, map[string]any{"ref": c.Ref, "url": c.URL, "reason": reason})
			case c.State == domain.ChangeRequestMerged:
				// first seen by the close: the poll did not see the merge yet
				e.auditSystem(cctx, "rollout.change_request.merged", r, map[string]any{"ref": c.Ref, "url": c.URL, "mergeCommit": c.MergeCommit})
			}
		}
		if err != nil {
			// The rollout may be at its end and no later tick may retry: leave
			// a trace for the operators.
			e.log.Warn("closing requests failed", "rollout_id", r.ID, "executor", r.Executor, "error", err)
			e.auditSystem(cctx, "rollout.change_request.close_failed", r, map[string]any{"reason": reason, "error": err.Error()})
		}
		mu.Lock()
		late := abandoned
		out = o
		mu.Unlock()
		if late {
			actx, cancel := context.WithTimeout(context.WithoutCancel(cctx), requestPollTimeout)
			defer cancel()
			e.applyCloseOutcome(actx, r, o)
		}
	})
	mu.Lock()
	defer mu.Unlock()
	if out == nil {
		abandoned = true
	}
	return out
}

// applyCloseOutcome stores the states that a close observed in the progress of
// the targets (the state and the merge commit of the request, and the text of
// the step). It is used for results that no tick applies: those of the abort
// path and those that arrive after the engine stopped waiting.
func (e *Engine) applyCloseOutcome(ctx context.Context, r *domain.Rollout, o *closeOutcome) {
	if o == nil || len(o.states) == 0 {
		return
	}
	rs := e.deps.Store.Rollouts()
	ts, _, err := rs.ListTargets(ctx, r.ID, store.TargetFilter{})
	if err != nil {
		e.log.Warn("recording the state of the requests failed", "rollout_id", r.ID, "error", err)
		return
	}
	now := e.now()
	var upd []domain.RolloutTarget
	for i := range ts {
		t := &ts[i]
		cr := openChange(t)
		if cr == nil {
			continue
		}
		st, ok := o.states[cr.Ref]
		if !ok || st.State == domain.ChangeRequestOpen {
			continue
		}
		next := *cr
		next.State, next.MergeCommit = st.State, st.MergeCommit
		p := *t.Progress
		p.ChangeRequest = &next
		p.UpdatedAt = now
		p.Steps = slices.Clone(p.Steps)
		if k := stepIndex(p.Steps, domain.StepInstalling); k >= 0 {
			p.Steps[k].Detail = requestDetail(next, t.ToRef, isInFlight(t.Status))
		}
		t.Progress = &p
		upd = append(upd, *t)
	}
	if len(upd) == 0 {
		return
	}
	if _, err := rs.UpdateTargets(ctx, upd); err != nil {
		e.log.Warn("recording the state of the requests failed", "rollout_id", r.ID, "error", err)
	}
}
