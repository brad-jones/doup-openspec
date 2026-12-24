package src

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakePlatform is a PlatformContainer that only observes: it has no branches & no open or closed pull requests, &
// answers listNewPrs with newPrs (or newErr), recording what it was asked.
type fakePlatform struct {
	newPrs   []doupplugin.PullRequest
	newErr   error
	newCalls int
	prefix   string
	since    time.Time
	// closed are the closed pull requests listClosedPrs answers with, of the branches asked for, & closedAsked those
	// branches.
	closed      []doupplugin.PullRequest
	closedAsked []string
}

func (*fakePlatform) CreatePr(context.Context, string, doupplugin.PullRequestContent) (doupplugin.PullRequest, error) {
	return doupplugin.PullRequest{}, errors.New("not observing")
}

func (*fakePlatform) UpdatePr(context.Context, int64, doupplugin.PullRequestContent) (doupplugin.PullRequest, error) {
	return doupplugin.PullRequest{}, errors.New("not observing")
}

func (*fakePlatform) ClosePr(context.Context, int64, *string) (doupplugin.PullRequest, error) {
	return doupplugin.PullRequest{}, errors.New("not observing")
}

func (*fakePlatform) ListOpenPrs(context.Context, string) ([]doupplugin.PullRequest, error) {
	return []doupplugin.PullRequest{}, nil
}

func (f *fakePlatform) ListClosedPrs(_ context.Context, branches []string) ([]doupplugin.PullRequest, error) {
	f.closedAsked = branches
	prs := []doupplugin.PullRequest{}
	for _, pr := range f.closed {
		if slices.Contains(branches, pr.HeadBranch) {
			prs = append(prs, pr)
		}
	}
	return prs, nil
}

func (f *fakePlatform) ListNewPrs(_ context.Context, prefix string, since time.Time) ([]doupplugin.PullRequest, error) {
	f.newCalls++
	f.prefix, f.since = prefix, since
	return f.newPrs, f.newErr
}

func (*fakePlatform) InspectBranches(context.Context, string) (doupplugin.RemoteBranches, error) {
	return doupplugin.RemoteBranches{DefaultBranch: "main", DefaultTip: "0", Branches: []doupplugin.RemoteBranch{}}, nil
}

func (*fakePlatform) Close(context.Context) error { return nil }

// observingRepo is a repo ready to observe with pc, at 10:20 UTC, its repo config's limits as given.
func observingRepo(pc PlatformContainer, limits doupconfig.PullRequestLimits) *repo {
	r := newRun(Options{})
	r.now = func() time.Time { return time.Date(2026, 12, 24, 20, 20, 5, 0, time.FixedZone("AEST", 10*60*60)) }
	config := &doupconfig.DoupRepoConfigFile{PullRequests: limits}
	return &repo{
		r: r, pc: pc, config: &repoConfig{merged: config}, pluginCalls: newSemaphore(2), gitOps: newSemaphore(1),
		report: &RepoReport{}, logger: discardLogger(nil),
	}
}

func intPtr(n int) *int { return &n }

// The "This hour's pull requests" scenario: the hour's pull requests are asked for since the start of the UTC hour.
func TestObserveCountsThisHoursPullRequests(t *testing.T) {
	pc := &fakePlatform{newPrs: []doupplugin.PullRequest{{Number: 7, HeadBranch: "doup/cargo/next/tokio-1"}}}
	p := observingRepo(pc, doupconfig.PullRequestLimits{MaxNewPerHourLimit: intPtr(2)})
	require.NoError(t, p.observe(t.Context()))
	assert.Equal(t, 1, pc.newCalls)
	assert.Equal(t, "doup/", pc.prefix)
	assert.Equal(t, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC), pc.since)
	assert.Equal(t, 1, p.state.NewThisHour)
	assert.Equal(t, Limits{MaxOpen: doupconfig.DefaultMaxOpen, MaxNewPerHour: 2}, p.state.Limits)
}

// The "Hourly limit off" scenario: without an hourly limit the hour's pull requests aren't asked for, so failing to
// list them can't fail the repo.
func TestObserveSkipsThisHoursPullRequestsWithoutAnHourlyLimit(t *testing.T) {
	pc := &fakePlatform{newErr: errors.New("boom")}
	p := observingRepo(pc, doupconfig.PullRequestLimits{})
	require.NoError(t, p.observe(t.Context()))
	assert.Zero(t, pc.newCalls)
	assert.Equal(t, Limits{MaxOpen: doupconfig.DefaultMaxOpen}, p.state.Limits)
}

// The "A rebase doesn't count" scenario: a rebase never creates a pull request, so it doesn't list the hour's.
func TestObserveSkipsThisHoursPullRequestsForARebase(t *testing.T) {
	pc := &fakePlatform{}
	p := observingRepo(pc, doupconfig.PullRequestLimits{MaxNewPerHourLimit: intPtr(2)})
	p.target = &doupplugin.PullRequest{Number: 3, HeadBranch: "doup/cargo/next/serde-1"}
	require.NoError(t, p.observe(t.Context()))
	assert.Zero(t, pc.newCalls)
}

// The "Listing new pull requests fails" scenario: observing fails with the listing's error.
func TestObserveFailsWhenThisHoursPullRequestsCantBeListed(t *testing.T) {
	boom := errors.New("boom")
	p := observingRepo(&fakePlatform{newErr: boom}, doupconfig.PullRequestLimits{MaxNewPerHourLimit: intPtr(2)})
	require.ErrorIs(t, p.observe(t.Context()), boom)
}

// The "Closed grouped pull request" scenario: the closed pull requests of a group's branches are listed too.
func TestObserveListsTheClosedPullRequestsOfGroups(t *testing.T) {
	types := DependencyState{
		Plugin: "bun", Dependency: doupplugin.Dependency{Name: "@types/node", CurrentVersion: "1.0.0"},
		Versions: &doupplugin.Versions{Next: "1.1.0"},
	}
	zod := DependencyState{
		Plugin: "bun", Dependency: doupplugin.Dependency{Name: "zod", CurrentVersion: "3.0.0"},
		Versions: &doupplugin.Versions{Next: "3.1.0"},
	}
	groupBranch := groupBranchOf("types", Next)
	pc := &fakePlatform{closed: []doupplugin.PullRequest{{Number: 4, HeadBranch: groupBranch, Version: "group-x"}}}
	p := observingRepo(pc, doupconfig.PullRequestLimits{})
	p.config.merged.DependencyRules = []doupconfig.DependencyRule{
		{Match: &doupconfig.DependencyMatch{Names: []string{"@types/*"}}, Group: "types"},
	}
	p.dependencies = []DependencyState{types, zod}
	require.NoError(t, p.observe(t.Context()))
	assert.ElementsMatch(t, []string{groupBranch, nextBranch(zod)}, pc.closedAsked)
	require.Len(t, p.state.ClosedPRs, 1)
	assert.Equal(t, int64(4), p.state.ClosedPRs[0].Number)
	assert.Equal(t, p.config.merged.DependencyRules, p.state.Rules)
}
