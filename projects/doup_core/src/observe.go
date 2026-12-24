package src

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/sync/errgroup"
)

// observe inspects the repo's doup branches, & lists its open doup pull requests, the closed pull requests of every
// available update & (when an hourly limit needs them) the pull requests created this UTC hour, concurrently, then
// builds the state reconciliation decides from.
func (p *repo) observe(ctx context.Context) error {
	limits := p.limits()
	// A rebase never creates a pull request, so it doesn't count the hour's.
	countNew := limits.MaxNewPerHour > 0 && p.target == nil
	since := p.r.now().UTC().Truncate(time.Hour)

	rules := p.rules()
	candidates := planUpdates(p.dependencies, rules).Branches()

	var branches map[string]BranchState
	var open, closed []doupplugin.PullRequest
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		branches, err = p.inspectBranches(gctx)
		return err
	})
	g.Go(func() error {
		return p.pluginCalls.with(gctx, func() (err error) {
			open, err = p.pc.ListOpenPrs(gctx, doupgit.BranchPrefix)
			return err
		})
	})
	var created []doupplugin.PullRequest
	if countNew {
		g.Go(func() error {
			return p.pluginCalls.with(gctx, func() (err error) {
				created, err = p.pc.ListNewPrs(gctx, doupgit.BranchPrefix, since)
				return err
			})
		})
	}
	if len(candidates) > 0 {
		g.Go(func() error {
			return p.pluginCalls.with(gctx, func() (err error) {
				closed, err = p.pc.ListClosedPrs(gctx, candidates)
				return err
			})
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}

	fingerprints := map[string]Fingerprint{}
	for _, e := range p.ecosystems {
		fingerprints[e.name] = e.fingerprint
	}
	p.state = &RepoState{
		Dependencies: p.dependencies,
		Failed:       p.failed,
		Skipped:      p.skipped,
		Branches:     branches,
		OpenPRs:      open,
		ClosedPRs:    closed,
		Fingerprints: fingerprints,
		Limits:       limits,
		NewThisHour:  len(created),
		Rules:        rules,
	}
	return nil
}

// rules are the repo config's dependency rules.
func (p *repo) rules() []doupconfig.DependencyRule {
	if p.config == nil || p.config.merged == nil {
		return nil
	}
	return p.config.merged.DependencyRules
}

// limits are the repo config's limits on new pull requests.
func (p *repo) limits() Limits {
	if p.config == nil || p.config.merged == nil {
		return Limits{}
	}
	prs := p.config.merged.PullRequests
	return Limits{MaxOpen: prs.MaxOpen(), MaxNewPerHour: prs.MaxNewPerHour()}
}

// inspectBranches inspects every doup branch: with the platform when it can, otherwise with git. It also learns the
// default branch, which pull requests merge into.
func (p *repo) inspectBranches(ctx context.Context) (map[string]BranchState, error) {
	var remote doupplugin.RemoteBranches
	err := p.pluginCalls.with(ctx, func() (err error) {
		remote, err = p.pc.InspectBranches(ctx, doupgit.BranchPrefix)
		return err
	})
	if isUnsupported(err) {
		return p.inspectBranchesWithGit(ctx)
	}
	if err != nil {
		return nil, err
	}
	p.defaultBranch = remote.DefaultBranch
	branches := make(map[string]BranchState, len(remote.Branches))
	for _, b := range remote.Branches {
		if !strings.HasPrefix(b.Name, doupgit.BranchPrefix) {
			continue
		}
		state := BranchState{Tip: b.Tip}
		if b.Comparison == nil {
			state.Foreign, state.Uncomparable = true, true
		} else {
			state.Foreign = p.foreign(b.Comparison.Authors)
			state.Behind = b.Comparison.Behind
		}
		branches[b.Name] = state
	}
	return branches, nil
}

// inspectBranchesWithGit lists origin's heads, then fetches each doup branch into a throwaway repo to compare it with
// the default branch, at most `concurrency.git_operations` at once, reporting each as it starts & finishes.
func (p *repo) inspectBranchesWithGit(ctx context.Context) (map[string]BranchState, error) {
	var heads doupgit.RemoteHeads
	if err := p.gitOps.with(ctx, func() (err error) {
		heads, err = p.clone.RemoteHeads(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	p.defaultBranch = heads.DefaultBranch
	var names []string
	for name := range heads.BranchTips {
		if strings.HasPrefix(name, doupgit.BranchPrefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	branches := make(map[string]BranchState, len(names))
	var mu sync.Mutex
	done := 0
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Go(func() {
			state := BranchState{Tip: heads.BranchTips[name]}
			err := p.gitOps.with(ctx, func() error {
				p.r.events.emit(BranchInspecting{Repo: p.job.id, Branch: name})
				status, err := p.clone.BranchStatusIsolated(ctx, name, heads)
				if err == nil {
					state.Foreign, state.Behind = p.foreign(status.Authors), status.Behind
				}
				return err
			})
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				p.logger.WarnContext(ctx, "couldn't compare a branch with the default branch, so it's left alone",
					"branch", name, "error", err)
				state.Foreign, state.Uncomparable = true, true
			}
			// Counting & reporting together keeps the counts in order.
			mu.Lock()
			defer mu.Unlock()
			branches[name] = state
			done++
			p.r.events.emit(BranchInspected{Repo: p.job.id, Branch: name, Done: done, Total: len(names), Err: err})
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return branches, nil
}

// foreign is whether anyone but doup authored any of a branch's own commits.
func (p *repo) foreign(authors []string) bool {
	identity := p.clone.Identity().Email
	return slices.ContainsFunc(authors, func(author string) bool { return !strings.EqualFold(author, identity) })
}
