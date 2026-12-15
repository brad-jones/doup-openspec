package src

import (
	"context"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// UpdateLocal updates only the repo checked out at, or above, dir (the current dir when empty), eg: to try out a
// change to its doup config before committing it. Its config & lock file are read from the checkout as they are,
// uncommitted changes included, & may reference any env var. Everything else runs in a fresh clone of origin, as for
// the bot's repos, so the checkout is never changed. The clone uses the bot config's repo that is the same repo as
// origin, when there is one: its origin, auth & env scope. Otherwise origin is cloned with the bot config's shared
// auth, if any, & only the `DOUP_REPO_*` env overrides apply.
//
// It fails before anything runs when dir isn't in a working tree, the repo has no origin or its config can't be
// loaded. Otherwise every error is in the report, as for Update.
func UpdateLocal(ctx context.Context, dir string, opts Options) (*UpdateReport, error) {
	r := newRun(opts)
	if dir == "" {
		dir = "."
	}
	local, err := doupgit.DiscoverLocal(ctx, dir)
	if err != nil {
		return nil, err
	}
	job := repoJob{
		id:       RepoID{Index: -1, Origin: doupgit.RedactURL(local.Origin)},
		cloneURL: local.Origin,
		auth:     r.bot.Auth.ForOrigin(local.Origin),
	}
	options := []doupconfig.Option{doupconfig.WithStartDir(dir), doupconfig.WithBotConfig(r.bot)}
	for i, repo := range r.bot.Repos {
		if doupgit.SameRepo(repo.Origin, local.Origin) {
			job.id = RepoID{Index: i, Origin: doupgit.RedactURL(repo.Origin)}
			job.cloneURL, job.auth = repo.Origin, repoAuth(r.bot, &repo)
			options = append(options, doupconfig.WithEnvScope(doupconfig.RepoEnvPrefix(i)))
			break
		}
	}
	job.preloaded, err = loadRepoConfig(options...)
	if err != nil {
		return nil, err
	}
	return r.update(ctx, []repoJob{job}), nil
}

// repoAuth is a bot repo's own auth, else the bot config's shared auth for its origin.
func repoAuth(bot *doupconfig.DoupBotConfigFile, repo *doupconfig.DoupBotRepo) *doupconfig.DoupBotRepoAuth {
	if repo.Auth != nil {
		return repo.Auth
	}
	return bot.Auth.ForOrigin(repo.Origin)
}
