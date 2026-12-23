package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

type updateFlags struct {
	dryRun, local, allowUnlocked bool
}

func (a *app) updateCommand() *cobra.Command {
	var flags updateFlags
	cmd := &cobra.Command{
		Use:   "update [--local [DIR]]",
		Short: "Updates the dependencies of every repo of the bot config, or of the repo checked out locally.",
		Long: "Updates the dependencies of every repo of the bot config (doupbot.yaml & DOUP_BOT_* env vars), opening,\n" +
			"updating & closing pull requests.\n\n" +
			"With --local, updates only the repo checked out at, or above, DIR (the current dir by default). Its\n" +
			"doup.yaml & doup.lock are read from the checkout as they are, uncommitted changes included, while its\n" +
			"dependencies are updated in a fresh clone of its origin's default branch. The bot config is optional.\n" +
			"Without --dry-run, pull requests really are opened.",
		Example: "  doup update\n  doup update --dry-run\n  doup update --local\n" +
			"  doup update --local ../app --allow-unlocked",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return fmt.Errorf("invalid argument %q: update takes at most one DIR", args[1])
			}
			if len(args) == 1 && !flags.local {
				return fmt.Errorf("invalid argument %q: DIR is only accepted with --local", args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			if len(args) == 1 {
				dir = args[0]
			}
			return a.update(cmd, flags, dir)
		},
	}
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false,
		"work out every action without carrying any out: nothing is pushed & no pull request is touched")
	cmd.Flags().BoolVar(&flags.local, "local", false,
		"update only the repo checked out at, or above, DIR (default: the current dir)")
	cmd.Flags().BoolVar(&flags.allowUnlocked, "allow-unlocked", false,
		"run a plugin with an exact tag missing from doup.lock as the image the container runtime already has, "+
			"eg: one built locally; it is never pulled")
	return cmd
}

func (a *app) update(cmd *cobra.Command, flags updateFlags, dir string) error {
	ctx := cmd.Context()
	cacheDir, err := doupcore.CacheDir(a.getenv)
	if err != nil {
		return err
	}
	bot, err := loadBot(flags.local)
	if err != nil {
		return err
	}
	a.secrets.add(botSecrets(bot)...)

	opts := doupcore.Options{
		Bot:           bot,
		Version:       version,
		DryRun:        flags.dryRun,
		AllowUnlocked: flags.allowUnlocked,
		Logger:        a.logger,
		CacheDir:      cacheDir,
	}
	return a.runPipeline(ctx, flags.local, opts, func(ctx context.Context, opts doupcore.Options,
	) (*doupcore.UpdateReport, error) {
		if flags.local {
			return a.runLocal(ctx, dir, opts)
		}
		return a.runUpdate(ctx, opts), nil
	})
}

// runPipeline runs the update pipeline through run, showing its progress (local mode's view when local), then writes
// its report & fails unless every repo was successful. An error from run fails without a report.
func (a *app) runPipeline(
	ctx context.Context,
	local bool,
	opts doupcore.Options,
	run func(context.Context, doupcore.Options) (*doupcore.UpdateReport, error),
) error {
	progress := a.newProgress(ctx, local)
	opts.Observer = progress.observer()
	report, err := run(ctx, opts)
	progress.close()
	if err != nil {
		return err
	}

	writeReport(a.stdout, a.outProfile, a.secrets, report)
	if failed := len(report.FailedRepos()); failed > 0 {
		if failed == 1 {
			return fmt.Errorf("1 repo wasn't successful")
		}
		return fmt.Errorf("%d repos weren't successful", failed)
	}
	return nil
}

// errNoRepos is why bot mode can't run without any repo.
var errNoRepos = errors.New(
	"the bot config has no repos: add them to a doupbot.* file or as DOUP_BOT_REPOS__<n>__ORIGIN env vars, " +
		"or update the repo checked out here with --local",
)

// loadBot loads the bot config, which needs a repo unless in local mode.
func loadBot(local bool) (*doupconfig.DoupBotConfigFile, error) {
	loaded, err := doupconfig.LoadBotOrDefault()
	if err != nil {
		return nil, fmt.Errorf("failed to load the bot config: %w", err)
	}
	if !local && len(loaded.Merged.Repos) == 0 {
		return nil, errNoRepos
	}
	return loaded.Merged, nil
}

// botSecrets is every secret value & credential in the bot config, for the redactor.
func botSecrets(bot *doupconfig.DoupBotConfigFile) []string {
	var values []string
	for _, secret := range bot.Secrets {
		values = append(values, string(secret.Value))
	}
	addAuth := func(https *doupconfig.HTTPSAuth, ssh *doupconfig.SSHAuth) {
		if https != nil {
			values = append(values, https.Pass)
		}
		if ssh != nil {
			values = append(values, ssh.Key)
		}
	}
	if bot.Auth != nil {
		addAuth(bot.Auth.HTTPS, bot.Auth.SSH)
	}
	for _, repo := range bot.Repos {
		if repo.Auth != nil {
			addAuth(repo.Auth.HTTPS, repo.Auth.SSH)
		}
	}
	return values
}
