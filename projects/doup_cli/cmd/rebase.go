package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

func (a *app) rebaseCommand() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "rebase PR_URL",
		Short: "Brings one doup pull request up to date with its default branch.",
		Long: "Brings the one doup pull request at PR_URL up to date with its default branch, as doup update would,\n" +
			"without touching any other pull request or branch, eg: after a merge ahead of it in a merge queue left it\n" +
			"conflicting.\n\n" +
			"Its repo is the bot config's repo (doupbot.yaml & DOUP_BOT_* env vars) whose origin is on PR_URL's host, at\n" +
			"a path PR_URL's path starts with. The pull request is rebuilt on the latest default branch when doup update\n" +
			"would rebuild it, skipped when it is up to date or someone else pushed to it, & closed (its branch deleted)\n" +
			"when it is no longer wanted. A rebase never opens a pull request. Without --dry-run, it really is changed.",
		Example: "  doup rebase https://github.com/acme/app/pull/42\n" +
			"  doup rebase --dry-run https://github.com/acme/app/pull/42",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf("rebase takes exactly one PR_URL, got %d arguments", len(args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.rebase(cmd.Context(), args[0], dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"work out what would be done to the pull request without doing it: nothing is pushed & it isn't touched")
	return cmd
}

// errNoReposRebase is why a rebase can't run without any repo.
var errNoReposRebase = errors.New(
	"the bot config has no repos: add the pull request's repo to a doupbot.* file or as DOUP_BOT_REPOS__<n>__ORIGIN " +
		"env vars",
)

func (a *app) rebase(ctx context.Context, prURL string, dryRun bool) error {
	cacheDir, err := doupcore.CacheDir(a.getenv)
	if err != nil {
		return err
	}
	bot, err := loadBot(false)
	if errors.Is(err, errNoRepos) {
		return errNoReposRebase
	}
	if err != nil {
		return err
	}
	a.secrets.add(botSecrets(bot)...)
	if parsed, err := url.Parse(prURL); err == nil && parsed.User != nil {
		if password, ok := parsed.User.Password(); ok {
			a.secrets.add(password)
		}
	}

	opts := doupcore.Options{Bot: bot, Version: version, DryRun: dryRun, Logger: a.logger, CacheDir: cacheDir}
	return a.runPipeline(ctx, false, opts, func(ctx context.Context, opts doupcore.Options,
	) (*doupcore.UpdateReport, error) {
		return a.runRebase(ctx, prURL, opts)
	})
}
