package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	// Time zones are checked with Go's own database, so the same on every OS, see ValidateTimeZone.
	_ "time/tzdata"

	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// errInitNeedsTerminal is why init can't run without a terminal.
var errInitNeedsTerminal = errors.New("invalid usage: doup init asks questions, so needs stdin & stderr to be a " +
	"terminal: without one, write a doup.yaml by hand, see https://github.com/brad-jones/doup-openspec#readme")

// initCancelledCode is the exit status of a cancelled init, as a shell gives a process ended by SIGINT.
const initCancelledCode = 130

// dryRunHint retries a dry run with more detail.
const dryRunHint = "`doup update --local --dry-run -v` tries again, with more detail"

type initFlags struct {
	dir string
}

func (a *app) initCommand() *cobra.Command {
	var flags initFlags
	cmd := &cobra.Command{
		Use:   "init [--dir DIR]",
		Short: "Sets up the repo checked out here to have its dependencies updated by doup, asking a few questions.",
		Long: "A guided onboarding that sets up the repo checked out at, or above, the current dir (or DIR) to have\n" +
			"its dependencies updated by doup.\n\n" +
			"It asks which platform hosts the repo & how to reach it, whether to run doup on a schedule with\n" +
			"GitHub Actions (when, in which time zone, & with which token) & which ecosystems to keep up to date,\n" +
			"suggesting answers from the repo's origin, manifests & workflows. Once you confirm, it pins every\n" +
			"plugin to its highest release & writes doup.yaml, .github/workflows/doup.yaml & doup.lock, writing\n" +
			"nothing unless everything resolves. It then offers a dry run, as doup update --local --dry-run, &\n" +
			"says what's left to do.\n\n" +
			"It asks questions, so needs stdin & stderr to be a terminal. Ctrl+C or Esc cancels, writing nothing\n" +
			"until the files are written.",
		Example: "  doup init\n  doup init --dir ../app",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("invalid argument %q: init takes no arguments, set up another repo with --dir DIR",
					args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.initRepo(cmd.Context(), flags)
		},
	}
	cmd.Flags().StringVar(&flags.dir, "dir", "",
		"set up the repo checked out at, or above, DIR (default: the current dir)")
	return cmd
}

// initSession is one run of init: what it found, & how it asks.
type initSession struct {
	a *app
	p prompter
	d *doupcore.InitDiscovery
	// github is GitHub's answers, when it's the platform.
	github *gitHubAnswers
}

func (a *app) initRepo(ctx context.Context, flags initFlags) error {
	if !a.terminal() {
		return errInitNeedsTerminal
	}
	discovery, err := a.runDiscoverInit(ctx, flags.dir)
	if err != nil {
		return err
	}
	s := &initSession{a: a, p: maskedPrompter{prompter: a.newPrompter(), secrets: a.secrets}, d: discovery}
	if err := s.run(ctx); errors.Is(err, errCancelled) {
		s.p.errorf("Cancelled, nothing was written")
		return &exitError{code: initCancelledCode}
	} else if err != nil {
		return err
	}
	return nil
}

func (s *initSession) run(ctx context.Context) error {
	s.p.info("Setting up the repo at " + s.d.Root)
	if existing := s.d.ExistingConfig; existing != "" {
		replace, err := s.p.confirm(ctx, existing+" already exists, replace it?", false)
		if err != nil {
			return err
		}
		if !replace {
			s.p.warn("Left " + existing + " as it is, `doup add` & `doup remove` change its plugins")
			return nil
		}
	}

	info, err := s.askPlatform(ctx)
	if err != nil {
		return err
	}
	var platform doupcore.InitPlatform
	switch info.Name {
	case "github":
		if s.github, err = s.askGitHub(ctx); err != nil {
			return err
		}
		platform = s.github.settings
	default:
		return fmt.Errorf("doup init can't set up %s yet", info.Label)
	}
	ecosystems, err := s.askEcosystems(ctx)
	if err != nil {
		return err
	}
	plan := doupcore.InitPlan{Platform: platform, Ecosystems: ecosystems}

	s.p.note("Ready to write", s.summary(plan))
	write, err := s.p.confirm(ctx, "Write these files?", true)
	if err != nil {
		return err
	}
	if !write {
		s.p.warn("Nothing was written")
		return nil
	}

	report, interrupted, err := s.write(ctx, plan)
	if err != nil {
		return err
	}
	s.reportWritten(report)
	switch {
	case interrupted:
		s.p.warn("Skipped the dry run, as doup init was interrupted while the files were written")
	case s.d.Origin == "":
		s.p.warn("Skipped the dry run, as the repo has no origin remote for it to clone")
	default:
		s.dryRun(ctx, platform)
	}
	s.p.note("Next steps", s.nextSteps(report))
	s.p.success("All set!")
	return nil
}

// askPlatform asks which platform hosts the repo, preselecting the one detected.
func (s *initSession) askPlatform(ctx context.Context) (doupcore.PlatformInfo, error) {
	labels := make([]string, len(doupcore.Platforms))
	for i, info := range doupcore.Platforms {
		labels[i] = info.Label
	}
	detected := s.d.Platform
	switch {
	case detected != nil:
		s.p.info(fmt.Sprintf("Detected %s from the origin %s", detected.Label, s.d.Origin))
	case s.d.Origin != "":
		s.p.warn(fmt.Sprintf("Couldn't tell which platform hosts the origin %s, doup supports %s today, pick the "+
			"one it is", s.d.Origin, strings.Join(labels, ", ")))
	default:
		s.p.warn("The repo has no origin remote, so its platform couldn't be detected")
	}
	options := make([]choice, len(doupcore.Platforms))
	def := ""
	for i, info := range doupcore.Platforms {
		options[i] = choice{value: info.Name, label: info.Label}
		if detected != nil && detected.Name == info.Name {
			options[i].hint, def = "detected", info.Name
		}
	}
	name, err := s.p.selectOne(ctx, "Which platform hosts the repo?", options, def)
	if err != nil {
		return doupcore.PlatformInfo{}, err
	}
	for _, info := range doupcore.Platforms {
		if info.Name == name {
			return info, nil
		}
	}
	return doupcore.PlatformInfo{}, fmt.Errorf("unknown platform %q", name)
}

// askEcosystems asks which ecosystems to keep up to date, at least one, preselecting those detected.
func (s *initSession) askEcosystems(ctx context.Context) ([]string, error) {
	if len(s.d.Ecosystems) == 0 {
		s.p.warn("Found no manifests of an ecosystem doup supports, pick the ones the repo uses")
	}
	options := make([]choice, len(doupcore.Ecosystems))
	var defs []string
	for i, info := range doupcore.Ecosystems {
		options[i] = choice{value: info.Name, label: info.Label}
		for _, detected := range s.d.Ecosystems {
			if detected.Info.Name == info.Name {
				options[i].hint = foundHint(detected.Manifests)
				defs = append(defs, info.Name)
			}
		}
	}
	return s.p.selectMany(ctx, "Which kinds of dependencies should doup keep up to date?", options, defs,
		func(chosen []string) error {
			if len(chosen) == 0 {
				return errors.New("pick at least one")
			}
			return nil
		})
}

// foundHint is where an ecosystem was found, eg: `found go.work & 2 more`.
func foundHint(manifests []string) string {
	switch len(manifests) {
	case 0:
		return ""
	case 1:
		return "found " + manifests[0]
	default:
		return fmt.Sprintf("found %s & %d more", manifests[0], len(manifests)-1)
	}
}

// summary is what's about to be written, for the user to confirm.
func (s *initSession) summary(plan doupcore.InitPlan) string {
	rows := [][2]string{{"Platform", plan.Platform.Info().Label}}
	if s.github != nil {
		rows = append(rows, s.github.summary()...)
	}
	labels := make([]string, 0, len(plan.Ecosystems))
	for _, name := range plan.Ecosystems {
		for _, info := range doupcore.Ecosystems {
			if info.Name == name {
				labels = append(labels, info.Label)
			}
		}
	}
	rows = append(rows, [2]string{"Ecosystems", strings.Join(labels, ", ")})
	files := []string{doupcore.InitConfigName, "doup.lock"}
	var removes []string
	for _, name := range []string{"doup.json", "doup.yml"} {
		if exists(filepath.Join(s.d.Root, name)) {
			removes = append(removes, name)
		}
	}
	if s.github != nil && s.github.settings.Actions != nil {
		files = append(files, doupcore.GitHubWorkflowPath)
		if s.github.existing != "" && s.github.existing != doupcore.GitHubWorkflowPath {
			removes = append(removes, s.github.existing)
		}
	}
	rows = append(rows, [2]string{"Files", strings.Join(files, ", ")})
	if len(removes) > 0 {
		rows = append(rows, [2]string{"Removes", strings.Join(removes, ", ")})
	}
	width := 0
	for _, row := range rows {
		width = max(width, len(row[0]))
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = fmt.Sprintf("%-*s  %s", width, row[0], row[1])
	}
	return strings.Join(lines, "\n")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// write sets up the repo while a spinner shows, pinned to doup's release, or the latest release for a development
// build. A failure that came of an interrupt, before anything was written, is a cancellation.
func (s *initSession) write(ctx context.Context, plan doupcore.InitPlan) (*doupcore.InitReport, bool, error) {
	var report *doupcore.InitReport
	interrupted, err := s.p.spin(ctx, "Resolving the latest version of every plugin", func(ctx context.Context) error {
		release, err := s.a.releaseVersion(ctx)
		if err != nil {
			return err
		}
		report, err = s.a.runInit(ctx, doupcore.InitOptions{
			Discovery: s.d, Plan: plan, Version: release, Logger: s.a.logger,
		})
		return err
	})
	if err != nil {
		if interrupted {
			return nil, true, errCancelled
		}
		return nil, false, err
	}
	return report, interrupted, nil
}

// releaseVersion is the doup release to pin to: this doup's own, or the latest release for a development build.
func (a *app) releaseVersion(ctx context.Context) (string, error) {
	if doupcore.IsRelease(version) {
		return version, nil
	}
	latest, err := a.latestRelease(ctx)
	if err != nil {
		return "", fmt.Errorf("doup %s is a development build, so the files are pinned to the latest doup release, "+
			"which couldn't be found: %w", version, err)
	}
	return latest, nil
}

// latestDoupRelease is doup's latest release on GitHub, eg: `0.2.0`, sending GITHUB_TOKEN (else GH_TOKEN) when set.
func (a *app) latestDoupRelease(ctx context.Context) (string, error) {
	token := a.getenv("GITHUB_TOKEN")
	if token == "" {
		token = a.getenv("GH_TOKEN")
	}
	a.secrets.add(token)
	release, err := doupselfupdate.New(doupselfupdate.Options{Token: token, UserAgent: "doup/" + version}).
		Latest(ctx)
	if err != nil {
		return "", err
	}
	return release.Version.String(), nil
}

// reportWritten lists the files written & removed, & the plugins.
func (s *initSession) reportWritten(report *doupcore.InitReport) {
	for _, removed := range report.Removed {
		s.p.info("Removed " + removed)
	}
	s.p.success(fmt.Sprintf("Wrote %s\nwith %s", strings.Join(writtenFiles(report), ", "),
		strings.Join(report.Plugins, ", ")))
}

// writtenFiles are the files init wrote: the config, the lock when it changed, & the CI files.
func writtenFiles(report *doupcore.InitReport) []string {
	files := []string{report.ConfigPath}
	if report.Lock != nil && report.Lock.Written {
		files = append(files, report.Lock.Path)
	}
	return append(files, report.CIFiles...)
}

// nextSteps are what's left for the user to do, numbered.
func (s *initSession) nextSteps(report *doupcore.InitReport) string {
	commit := "Commit " + strings.Join(writtenFiles(report), ", ")
	if len(report.Removed) > 0 {
		commit += ", & the removal of " + strings.Join(report.Removed, ", ")
	}
	steps := []string{commit}
	if s.github != nil {
		steps = append(steps, s.github.nextSteps()...)
	}
	steps = append(steps, "Read more about doup at https://github.com/brad-jones/doup-openspec#readme")
	for i, step := range steps {
		steps[i] = fmt.Sprintf("%d. %s", i+1, step)
	}
	return strings.Join(steps, "\n")
}
