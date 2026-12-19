package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// releaseNotes are a dependency's release notes, fetched once, on first use.
type releaseNotes struct {
	target string
	once   sync.Once
	notes  []doupplugin.EcosystemReleaseNote
	err    error
}

// execute carries out the repo's actions: its updates first, then closes, then deletes. A dry run only plans them.
func (p *repo) execute(ctx context.Context) error {
	results := make([]ActionResult, len(p.actions))
	for i, action := range p.actions {
		results[i] = ActionResult{Action: action, Outcome: Outcome{Kind: OutcomePlanned}}
		if action.Kind == ActionSkip {
			results[i].Outcome.Kind = OutcomeSkipped
		}
	}
	p.report.Actions = results
	if p.r.opts.DryRun {
		return nil
	}

	notes := p.releaseNotesOf()
	p.each(ctx, results, func(a *Action) bool { return a.Kind == ActionSkip },
		func(context.Context, ActionID, *Action) Outcome { return Outcome{Kind: OutcomeSkipped} })
	p.each(ctx, results, func(a *Action) bool { return a.Kind == ActionCreatePr || a.Kind == ActionUpdatePr },
		func(ctx context.Context, id ActionID, a *Action) Outcome { return p.applyUpdate(ctx, id, a, notes) })
	p.linkPairs(ctx, results, notes)
	p.each(ctx, results, func(a *Action) bool { return a.Kind == ActionClosePr }, p.closePr)
	failedCloses := map[string]bool{}
	for _, result := range results {
		if result.Action.Kind == ActionClosePr && result.Outcome.Kind == OutcomeFailed {
			failedCloses[result.Action.Branch] = true
		}
	}
	p.each(ctx, results, func(a *Action) bool { return a.Kind == ActionDeleteBranch },
		func(ctx context.Context, id ActionID, a *Action) Outcome {
			if failedCloses[a.Branch] {
				return Outcome{Kind: OutcomeNotAttempted}
			}
			return p.deleteBranch(ctx, id, a)
		})
	return nil
}

// each carries out the actions picked, concurrently, recording & reporting each outcome as it finishes. An action's id
// is its index in the plan.
func (p *repo) each(ctx context.Context, results []ActionResult, pick func(*Action) bool,
	do func(context.Context, ActionID, *Action) Outcome,
) {
	var wg sync.WaitGroup
	for i := range results {
		action := &results[i].Action
		if !pick(action) {
			continue
		}
		wg.Go(func() {
			actionCtx, end := startSpan(ctx, "action", attrAction.String(action.Describe()))
			outcome := do(actionCtx, ActionID(i), action)
			end(&outcome.Err)
			results[i].Outcome = outcome
			switch outcome.Kind {
			case OutcomeFailed:
				p.logger.ErrorContext(ctx, "failed "+action.Describe(), "action", action.Describe(),
					"error", outcome.Err)
			case OutcomeDone:
				p.logger.DebugContext(ctx, "done "+action.Describe(), "action", action.Describe(), "url", outcome.URL)
			}
			p.r.events.emit(ActionFinished{Repo: p.job.id, ID: ActionID(i), Action: *action, Outcome: outcome})
		})
	}
	wg.Wait()
}

// releaseNotesOf are the release notes of every dependency with an update to build, each to be fetched up to its
// newest update's version.
func (p *repo) releaseNotesOf() map[string]*releaseNotes {
	notes := map[string]*releaseNotes{}
	for _, action := range p.actions {
		if action.Kind != ActionCreatePr && action.Kind != ActionUpdatePr {
			continue
		}
		key := dependencyKey(action.Update)
		existing, ok := notes[key]
		switch {
		case !ok:
			notes[key] = &releaseNotes{target: action.Update.To}
		case action.Update.Kind == Latest:
			existing.target = action.Update.To
		}
	}
	return notes
}

func dependencyKey(u *PlannedUpdate) string {
	return u.Plugin + "\x00" + u.Dependency.Name + "\x00" + u.Registry()
}

// fetch fetches the notes once, from the dependency's ecosystem, at most `concurrency.plugin_calls` at once.
func (n *releaseNotes) fetch(
	ctx context.Context,
	p *repo,
	u *PlannedUpdate,
) ([]doupplugin.EcosystemReleaseNote, error) {
	n.once.Do(func() {
		n.err = p.pluginCalls.with(ctx, func() (err error) {
			n.notes, err = p.ecosystem(u.Plugin).container.FetchReleaseNotes(ctx, u.Dependency, n.target)
			return err
		})
		if n.err != nil {
			p.logger.WarnContext(ctx, "couldn't fetch release notes, the pull request will say so",
				"plugin", u.Plugin, "dependency", u.Dependency.Name, "error", n.err)
			return
		}
		// Outside the fetch's slot, as filling in takes slots of its own.
		p.fillNotes(ctx, u, n.notes)
	})
	return n.notes, n.err
}

// applyUpdate builds an update, once it holds its `concurrency.apply_updates` slot: in a fresh worktree of its branch,
// leased at the tip it was observed at, with a fresh writable container of its ecosystem. Then, without the slot, it
// commits & pushes it, & creates or updates its pull request. It reports its start & each step (ADR-0044).
func (p *repo) applyUpdate(ctx context.Context, id ActionID, a *Action, notes map[string]*releaseNotes) Outcome {
	u := a.Update
	fail := func(op ActionOp, err error) Outcome {
		return Outcome{Kind: OutcomeFailed, Err: &ActionError{Action: a.Describe(), Op: op, Err: err}}
	}
	step := func(s Step) { p.r.events.emit(ActionStep{Repo: p.job.id, ID: id, Step: s}) }

	var worktree *doupgit.Worktree
	defer func() {
		if worktree != nil {
			err := p.withClone(func() error { return worktree.Remove(context.WithoutCancel(ctx)) })
			p.warnOn(ctx, err, "failed to remove a worktree", u.Plugin)
		}
	}()
	op := OpApply
	err := p.r.apply.with(ctx, func() error {
		p.r.events.emit(ActionStarted{Repo: p.job.id, ID: id, Action: *a})
		step(StepWorktree)
		err := p.withClone(func() (err error) {
			worktree, err = p.clone.WorktreeAddAt(ctx, u.Branch, a.Lease)
			return err
		})
		if err != nil {
			op = OpWorktree
			return err
		}
		return p.applyIn(ctx, id, a, worktree)
	})
	if err != nil {
		return fail(op, err)
	}

	step(StepCommit)
	err = p.withClone(func() error {
		_, err := worktree.Commit(ctx, CommitMessage(u))
		return err
	})
	if errors.Is(err, doupgit.ErrNothingToCommit) {
		err = ErrNothingChanged
	}
	if err != nil {
		return fail(OpCommit, err)
	}
	step(StepPush)
	if err := p.gitOps.with(ctx, func() error { return worktree.PushForce(ctx) }); err != nil {
		return fail(OpPush, err)
	}

	step(StepNotes)
	releaseNotes, notesErr := notes[dependencyKey(u)].fetch(ctx, p, u)
	var rebuilt Reason
	if a.Kind == ActionUpdatePr {
		rebuilt = a.Reason
	}
	content := p.contentOf(u, releaseNotes, notesErr, rebuilt)
	step(StepPullRequest)
	var pr doupplugin.PullRequest
	op = OpCreatePr
	err = p.pluginCalls.with(ctx, func() (err error) {
		if a.Kind == ActionUpdatePr {
			op = OpUpdatePr
			pr, err = p.pc.UpdatePr(ctx, a.PullRequest.Number, content)
		} else {
			pr, err = p.pc.CreatePr(ctx, u.Branch, content)
		}
		return err
	})
	if err != nil {
		return fail(op, err)
	}
	return Outcome{Kind: OutcomeDone, URL: pr.URL, PullRequest: &pr}
}

// contentOf is the content of an update's pull request, whose body links to u.OtherPR.
func (p *repo) contentOf(u *PlannedUpdate, notes []doupplugin.EcosystemReleaseNote, notesErr error,
	rebuilt Reason,
) doupplugin.PullRequestContent {
	pair := int64(0)
	if u.OtherPR != nil {
		pair = u.OtherPR.Number
	}
	return doupplugin.PullRequestContent{
		BaseBranch: p.defaultBranch, Title: CommitMessage(u), Body: prBody(u, notes, notesErr, rebuilt),
		Version: u.To, Fingerprint: p.ecosystem(u.Plugin).fingerprint.WithPair(pair).String(),
	}
}

// linkPairs updates the pull requests that were just made without a link to their dependency's other pull request,
// as that one didn't exist yet. A failure is only logged: the link is out of date in the fingerprint, so the next
// run tries again.
func (p *repo) linkPairs(ctx context.Context, results []ActionResult, notes map[string]*releaseNotes) {
	made := map[string]*doupplugin.PullRequest{}
	for _, r := range results {
		switch {
		case r.Outcome.PullRequest != nil:
			made[r.Action.Branch] = r.Outcome.PullRequest
		case r.Action.Update != nil && r.Action.PullRequest != nil && r.Action.Kind != ActionCreatePr &&
			!isDeclined(&r.Action):
			made[r.Action.Branch] = r.Action.PullRequest
		}
	}
	var wg sync.WaitGroup
	for i, r := range results {
		a := r.Action
		if r.Outcome.PullRequest == nil || a.Update.Other == "" {
			continue
		}
		kind := Next
		if a.Update.Kind == Next {
			kind = Latest
		}
		other := made[branchOf(a.Update.Plugin, &a.Update.Dependency, kind)]
		if other == nil || (a.Update.OtherPR != nil && a.Update.OtherPR.Number == other.Number) {
			continue
		}
		wg.Go(func() {
			u := *a.Update
			linked := *other
			u.OtherPR = &linked
			var rebuilt Reason
			if a.Kind == ActionUpdatePr {
				rebuilt = a.Reason
			}
			releaseNotes, notesErr := notes[dependencyKey(&u)].fetch(ctx, p, &u)
			content := p.contentOf(&u, releaseNotes, notesErr, rebuilt)
			var updated doupplugin.PullRequest
			err := p.pluginCalls.with(ctx, func() (err error) {
				updated, err = p.pc.UpdatePr(ctx, r.Outcome.PullRequest.Number, content)
				return err
			})
			p.warnOn(ctx, err, "failed to link a pull request to its dependency's other one", u.Plugin)
			if err == nil {
				// The pointer is replaced, not the pull request changed: the other pull request's goroutine reads it.
				results[i].Outcome.PullRequest = &updated
			}
		})
	}
	wg.Wait()
}

func isDeclined(a *Action) bool {
	sk, ok := a.Reason.(SkipReason)
	return ok && sk.Kind == SkipClosed
}

// applyIn has the update's ecosystem apply it in a fresh writable container on the worktree, whose tools & plugin
// messages are reported as the action's, & tagged with its repo & action in the host's logs.
func (p *repo) applyIn(ctx context.Context, id ActionID, a *Action, worktree *doupgit.Worktree) error {
	u := a.Update
	e := p.ecosystem(u.Plugin)
	if e == nil {
		return fmt.Errorf("no ecosystem plugin is named %q", u.Plugin)
	}
	p.r.events.emit(ActionStep{Repo: p.job.id, ID: id, Step: StepStart})
	report := newActionReport(p.r.events, p.r.safe, p.job.id, id)
	container, err := e.plugin.Start(ctx, Workspace{
		Dir: worktree.Path(), Observer: report,
		LogAttrs: []slog.Attr{slog.String("repo", p.job.id.Origin), slog.String("action", a.Describe())},
	})
	if err != nil {
		return p.r.safe.pullError(err)
	}
	defer func() {
		p.warnOn(ctx, container.Close(context.WithoutCancel(ctx)), "failed to close a container", e.name)
	}()
	p.r.events.emit(ActionStep{Repo: p.job.id, ID: id, Step: StepApply})
	err = container.ApplyUpdates(ctx, u.Dependency, u.To)
	report.flush()
	return err
}

// closePr closes a pull request, posting why as a comment.
func (p *repo) closePr(ctx context.Context, id ActionID, a *Action) Outcome {
	p.r.events.emit(ActionStarted{Repo: p.job.id, ID: id, Action: *a})
	comment := closeComment(a.Reason)
	var pr doupplugin.PullRequest
	err := p.pluginCalls.with(ctx, func() (err error) {
		pr, err = p.pc.ClosePr(ctx, a.PullRequest.Number, &comment)
		return err
	})
	if err != nil {
		return Outcome{Kind: OutcomeFailed, Err: &ActionError{Action: a.Describe(), Op: OpClosePr, Err: err}}
	}
	return Outcome{Kind: OutcomeDone, URL: pr.URL}
}

// deleteBranch deletes a branch on the remote, leased at the tip it was observed at.
func (p *repo) deleteBranch(ctx context.Context, id ActionID, a *Action) Outcome {
	p.r.events.emit(ActionStarted{Repo: p.job.id, ID: id, Action: *a})
	err := p.gitOps.with(ctx, func() error { return p.clone.DeleteRemoteBranchAt(ctx, a.Branch, a.Lease) })
	if err != nil {
		return Outcome{Kind: OutcomeFailed, Err: &ActionError{Action: a.Describe(), Op: OpDeleteBranch, Err: err}}
	}
	return Outcome{Kind: OutcomeDone}
}

// withClone runs fn holding the clone's write lock.
func (p *repo) withClone(fn func() error) error {
	p.cloneMu.Lock()
	defer p.cloneMu.Unlock()
	return fn()
}
