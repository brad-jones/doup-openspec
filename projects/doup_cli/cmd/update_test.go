package main

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// Scenario: "Current directory".
func TestLocalRunsInTheCurrentDirectory(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.local)
	assert.Nil(t, r.update)
	assert.Empty(t, r.local.dir)
	opts := r.local.opts
	assert.Equal(t, version, opts.Version) // Scenario: "Development build".
	assert.False(t, opts.DryRun)
	assert.False(t, opts.AllowUnlocked) // Scenario: "Without the flag".
	assert.NotNil(t, opts.Bot, "a bot config is optional in local mode")
	assert.Empty(t, opts.Bot.Repos)
	assert.NotNil(t, opts.Logger)
	assert.NotNil(t, opts.Observer)
}

// Scenarios: "Given directory", "Local dry run" & "Locally built plugin".
func TestLocalRunsInTheGivenDirectoryWithTheGivenFlags(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local", "../app", "--dry-run", "--allow-unlocked")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app", r.local.dir)
	assert.True(t, r.local.opts.DryRun)
	assert.True(t, r.local.opts.AllowUnlocked)
}

// Scenario: "Two repos".
func TestBotModeRunsOverTheBotConfigsRepos(t *testing.T) {
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/one.git")
	t.Setenv("DOUP_BOT_REPOS__1__ORIGIN", "https://github.com/acme/two.git")
	r := runDoup(t, nil, fakes{}, "update", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.update)
	assert.Nil(t, r.local)
	assert.Len(t, r.update.Bot.Repos, 2)
	assert.True(t, r.update.DryRun)
}

// Scenario: "No bot config".
func TestBotModeFailsWithoutRepos(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "the bot config has no repos")
	assert.Nil(t, r.update, "nothing runs")
	assert.Empty(t, r.stdout)

	// Bot env vars without a repo still have none.
	t.Setenv("DOUP_BOT_CONCURRENCY__REPOS", "2")
	r = runDoup(t, nil, fakes{}, "update")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "the bot config has no repos")
	assert.Nil(t, r.update, "nothing runs")
}

// Scenario: "Not a repo".
func TestALocalPreCheckErrorFailsWithoutAReport(t *testing.T) {
	r := runDoup(t, nil, fakes{local: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
		return nil, errors.New("/tmp is not in a git working tree")
	}}, "update", "--local", "/tmp")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "/tmp is not in a git working tree")
	assert.Empty(t, r.stdout)
}

// Scenario: "Unexpected argument".
func TestUnexpectedArgumentsAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"update", "foo"}, {"update", "--local", "a", "b"}, {"update", "--nope"}} {
		r := runDoup(t, nil, fakes{}, args...)
		assert.Equal(t, 1, r.code, args)
		assert.Nil(t, r.update, args)
		assert.Nil(t, r.local, args)
	}
	r := runDoup(t, nil, fakes{}, "update", "foo")
	assert.Contains(t, r.stderr, `invalid argument "foo": DIR is only accepted with --local`)
}

// Scenario: "All successful".
func TestEverySuccessfulRepoExitsZero(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local")
	assert.Equal(t, 0, r.code)
	assert.Contains(t, r.stdout, "1 repo, 0 not successful")
}

// Scenario: "A dependency lookup failed".
func TestAnUnsuccessfulRepoExitsNonZeroAfterTheReport(t *testing.T) {
	r := runDoup(t, nil, fakes{local: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
			Repo: testRepo,
			DependencyErrors: []*doupcore.DependencyError{
				{Plugin: "go", Dependency: "golang.org/x/sync", Err: errors.New("proxy said 500")},
			},
		}}}, nil
	}}, "update", "--local")
	assert.Equal(t, 1, r.code)
	assert.Contains(
		t,
		r.stdout,
		`failed to look up the versions of "golang.org/x/sync", with plugin "go": proxy said 500`,
	)
	assert.Contains(t, r.stdout, "1 repo, 1 not successful")
	assert.Contains(t, r.stderr, "1 repo wasn't successful")
}

func TestBotConfigSecretsAreMaskedInEveryOutput(t *testing.T) {
	t.Setenv("DOUP_BOT_SECRETS__TOKEN__VALUE", "s3cr3t-value")
	t.Setenv("DOUP_BOT_SECRETS__TOKEN__HOSTS__0", "example.com")
	t.Setenv("DOUP_BOT_AUTH__HTTPS__USER", "x-access-token")
	t.Setenv("DOUP_BOT_AUTH__HTTPS__PASS", "p4ss-value")
	r := runDoup(t, nil, fakes{local: func(ctx context.Context, _ string, opts doupcore.Options) (
		*doupcore.UpdateReport, error,
	) {
		opts.Logger.WarnContext(ctx, "saw s3cr3t-value & p4ss-value")
		opts.Observer(doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
			Err: &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("p4ss-value refused")},
		}})
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
			Repo: testRepo,
			Err:  &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("s3cr3t-value refused")},
		}}}, nil
	}}, "update", "--local")
	assert.Equal(t, 1, r.code)
	for _, out := range []string{r.stdout, r.stderr} {
		assert.NotContains(t, out, "s3cr3t-value")
		assert.NotContains(t, out, "p4ss-value")
		assert.Contains(t, out, "<redacted>")
	}
}

// Scenario: "Update uses the cache dir" (core/cache), in both modes.
func TestUpdateUsesDOUPCACHEDIR(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"DOUP_CACHE_DIR": dir}
	r := runDoup(t, env, fakes{}, "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, dir, r.local.opts.CacheDir)

	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/one.git")
	r = runDoup(t, env, fakes{}, "update")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, dir, r.update.CacheDir)
}

// Scenario: "No cache dir" (core/cache).
func TestUpdateFailsWithoutACacheDir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir's rules are Linux's")
	}
	t.Setenv("DOUP_BOT_REPOS__0__ORIGIN", "https://github.com/acme/one.git")
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	for _, args := range [][]string{{"update"}, {"update", "--local"}} {
		r := runDoup(t, nil, fakes{}, args...)
		assert.Equal(t, 1, r.code, args)
		assert.Contains(t, r.stderr, "set DOUP_CACHE_DIR", args)
		assert.Nil(t, r.update, args)
		assert.Nil(t, r.local, args)
		assert.Empty(t, r.stdout, args)
	}
}
