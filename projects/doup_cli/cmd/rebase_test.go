package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

const prURL = "https://github.com/acme/app/pull/42"

// Scenario: "Rebase a pull request".
func TestRebaseRunsOverTheBotConfigWithTheURL(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{}, "rebase", prURL)
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.rebase)
	assert.Nil(t, r.update)
	assert.Nil(t, r.local)
	assert.Equal(t, prURL, r.rebase.url)
	opts := r.rebase.opts
	require.Len(t, opts.Bot.Repos, 1)
	assert.Equal(t, version, opts.Version)
	assert.False(t, opts.DryRun)
	assert.NotNil(t, opts.Logger)
	assert.NotNil(t, opts.Observer, "progress is shown")
	assert.Contains(t, r.stdout, "1 repo, 0 not successful")
}

// Scenario: "Dry run of a behind pull request".
func TestRebaseDryRunReachesThePipeline(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{}, "rebase", "--dry-run", prURL)
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, r.rebase.opts.DryRun)
}

// Scenarios: "No argument" & "Two arguments".
func TestRebaseTakesExactlyOneURL(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	for _, args := range [][]string{{"rebase"}, {"rebase", prURL, prURL + "3"}, {"rebase", "--nope", prURL}} {
		r := runDoup(t, nil, fakes{}, args...)
		assert.Equal(t, 1, r.code, args)
		assert.Nil(t, r.rebase, args)
		assert.Empty(t, r.stdout, args)
	}
	r := runDoup(t, nil, fakes{}, "rebase")
	assert.Contains(t, r.stderr, "rebase takes exactly one PR_URL, got 0 arguments")
}

// Scenario: "No bot config".
func TestRebaseFailsWithoutRepos(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "rebase", prURL)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "the bot config has no repos: add the pull request's repo")
	assert.NotContains(t, r.stderr, "--local")
	assert.Nil(t, r.rebase, "nothing runs")
	assert.Empty(t, r.stdout)
}

// Scenario: "URL of no repo".
func TestRebaseOfAURLOfNoRepoFailsWithoutAReport(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{rebase: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
		return nil, &doupcore.NoRepoForPullRequestError{URL: "https://github.com/acme/api/pull/42"}
	}}, "rebase", "https://github.com/acme/api/pull/42")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "no repo of the bot config has the pull request https://github.com/acme/api/pull/42")
	assert.Empty(t, r.stdout, "no report is written")
}

// Scenario: "Not a doup pull request".
func TestAnUnsuccessfulRebaseExitsNonZeroAfterTheReport(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{rebase: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
			Repo: testRepo,
			Err:  &doupcore.RepoError{Stage: doupcore.StageFind, Err: &doupcore.PullRequestNotFoundError{URL: prURL}},
		}}}, nil
	}}, "rebase", prURL)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stdout, "failed to find the pull request: "+prURL+" isn't an open doup pull request")
	assert.Contains(t, r.stdout, "1 repo, 1 not successful")
	assert.Contains(t, r.stderr, "1 repo wasn't successful")
}

// Scenario: "Quiet".
func TestQuietRebaseStillReports(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{}, "-q", "rebase", prURL)
	require.Equal(t, 0, r.code, r.stderr)
	assert.Nil(t, r.rebase.opts.Observer, "no progress")
	assert.Empty(t, r.stderr)
	assert.Contains(t, r.stdout, "1 repo, 0 not successful")
}

// Scenario: "Ctrl+C mid-rebase": a cancelled rebase still reports, & exits non-zero.
func TestACancelledRebaseStillReports(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := runDoup(t, nil, fakes{ctx: ctx, rebase: func(ctx context.Context, _ string, _ doupcore.Options,
	) (*doupcore.UpdateReport, error) {
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
			Repo: testRepo, Err: &doupcore.RepoError{Stage: doupcore.StageExecute, Err: ctx.Err()},
		}}}, nil
	}}, "rebase", prURL)
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stdout, "context canceled")
}

// The URL's password is redacted in every output.
func TestRebaseRedactsTheURLsPassword(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/app.git")
	r := runDoup(t, nil, fakes{rebase: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
		return nil, errors.New("echo https://u:hunter2@github.com/acme/app/pull/42")
	}}, "rebase", "https://u:hunter2@github.com/acme/app/pull/42")
	assert.Equal(t, 1, r.code)
	assert.NotContains(t, r.stderr, "hunter2")
	assert.NotContains(t, r.stdout, "hunter2")
}
