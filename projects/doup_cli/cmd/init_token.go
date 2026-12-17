package main

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// dryRun offers a dry run, the same as `doup update --local --dry-run`. Nothing it does fails init, as the files are
// written: a failure is reported with a hint, & a cancellation skips (or stops) it with a warning.
func (s *initSession) dryRun(ctx context.Context, platform doupcore.InitPlatform) {
	err := s.tryDryRun(ctx, platform)
	switch {
	case errors.Is(err, errCancelled) || ctx.Err() != nil:
		s.p.warn("The dry run was cancelled")
	case err != nil:
		s.p.errorf("The dry run failed: %v\n%s", err, dryRunHint)
	}
}

func (s *initSession) tryDryRun(ctx context.Context, platform doupcore.InitPlatform) error {
	run, err := s.p.confirm(ctx, "Do a dry run now? Nothing is pushed & no pull request is touched", true)
	if err != nil || !run {
		return err
	}
	a := s.a
	bot, err := loadBot(true)
	if err != nil {
		return err
	}
	a.secrets.add(botSecrets(bot)...)
	secret := platform.LocalSecret()
	if _, ok := bot.Secrets[secret.Name]; !ok {
		token, err := s.localToken(ctx, secret.Hosts)
		if err != nil {
			return err
		}
		if token == "" {
			s.p.warn("Skipped the dry run, as it needs a token to reach " + platform.Info().Label)
			return nil
		}
		if bot.Secrets == nil {
			bot.Secrets = doupconfig.BotSecrets{}
		}
		bot.Secrets[secret.Name] = doupconfig.BotSecret{Value: doupconfig.SecretValue(token), Hosts: secret.Hosts}
	}

	cacheDir, err := doupcore.CacheDir(a.getenv)
	if err != nil {
		return err
	}
	opts := doupcore.Options{
		Bot: bot, Version: version, DryRun: true, Logger: a.logger, CacheDir: cacheDir,
	}
	if a.showProgress() {
		opts.Observer = newProgress(a.stderr, a.errProfile, a.secrets, true).observe
	}
	s.p.info("Doing a dry run, the same as `doup update --local --dry-run`")
	report, err := a.runLocal(ctx, s.d.Root, opts)
	if err != nil {
		return err
	}
	writeReport(a.stderr, a.errProfile, a.secrets, report)
	switch {
	case ctx.Err() != nil:
		return errCancelled
	case len(report.FailedRepos()) > 0:
		s.p.errorf("The dry run failed, %s", dryRunHint)
	default:
		s.p.success("doup is ready to go, `doup update --local --dry-run` shows why it would do the above")
	}
	return nil
}

// localToken is a token for the dry run, from GITHUB_TOKEN, GH_TOKEN or the GitHub CLI, or pasted, as the user
// chooses, "" for none. Every token is masked before anything else is done with it.
func (s *initSession) localToken(ctx context.Context, hosts []string) (string, error) {
	s.p.info("The dry run needs a GitHub token to reach GitHub's API. Only doup's proxy ever sees it, & it only " +
		"sends it to " + strings.Join(hosts, ", "))
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		token := strings.TrimSpace(s.a.getenv(name))
		if token == "" {
			continue
		}
		s.a.secrets.add(token)
		use, err := s.p.confirm(ctx, "Use the token in $"+name+"?", true)
		if err != nil || use {
			return token, err
		}
	}

	if token := strings.TrimSpace(s.a.ghAuthToken(ctx, s.gitHubHost())); token != "" {
		s.a.secrets.add(token)
		use, err := s.p.confirm(ctx, "Use the GitHub CLI's token (`gh auth token`)?", true)
		if err != nil || use {
			return token, err
		}
	}

	token, err := s.p.password(ctx, "Paste a GitHub token (leave empty to skip the dry run)")
	token = strings.TrimSpace(token)
	s.a.secrets.add(token)
	return token, err
}

// gitHubHost is the host the GitHub CLI's token is for: github.com, or the origin's host on an Enterprise Server.
func (s *initSession) gitHubHost() string {
	if s.github == nil || s.github.settings.APIURL == "" {
		return "github.com"
	}
	if s.d.Location != nil {
		return s.d.Location.Host
	}
	if parsed, err := url.Parse(s.github.settings.APIURL); err == nil && parsed.Host != "" {
		return strings.ToLower(parsed.Host)
	}
	return "github.com"
}

// ghAuthToken is the GitHub CLI's token for host, "" when gh is missing, logged out or fails.
func ghAuthToken(ctx context.Context, host string) string {
	out, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", host).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
