package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// selfUpdater finds, downloads, verifies & installs doup's latest release, over doup_selfupdate.
type selfUpdater interface {
	Latest(ctx context.Context) (*doupselfupdate.Release, error)
	Download(ctx context.Context, asset *doupselfupdate.Asset, progress func(read int64)) ([]byte, error)
	Verify(ctx context.Context, archive []byte) error
	Unpack(asset *doupselfupdate.Asset, archive []byte) ([]byte, error)
	CheckWritable(exe string) error
	Install(ctx context.Context, exe string, executable []byte, version string) error
	CleanUp(exe string)
	ManagedBy(exe string) string
}

// libSelfUpdater is the selfUpdater of doup_selfupdate itself.
type libSelfUpdater struct {
	*doupselfupdate.Client
}

func newSelfUpdater(opts doupselfupdate.Options) selfUpdater {
	return libSelfUpdater{doupselfupdate.New(opts)}
}

func (libSelfUpdater) Unpack(asset *doupselfupdate.Asset, archive []byte) ([]byte, error) {
	return doupselfupdate.Unpack(asset, archive)
}

func (libSelfUpdater) CheckWritable(exe string) error { return doupselfupdate.CheckWritable(exe) }

func (libSelfUpdater) Install(ctx context.Context, exe string, executable []byte, version string) error {
	return doupselfupdate.Install(ctx, exe, executable, version)
}

func (libSelfUpdater) CleanUp(exe string) { doupselfupdate.CleanUp(exe) }

func (libSelfUpdater) ManagedBy(exe string) string { return doupselfupdate.ManagedBy(exe) }

// upgradePlan is an upgrade of the plugins worked out, which is only written once applied.
type upgradePlan interface {
	Report() *doupcore.UpgradeReport
	Apply() (*doupcore.UpgradeReport, error)
}

func planUpgrade(ctx context.Context, opts doupcore.UpgradeOptions) (upgradePlan, error) {
	plan, err := doupcore.PlanUpgrade(ctx, opts)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

// stdinAndStderrAreTerminals is whether questions can be asked & answered.
func stdinAndStderrAreTerminals() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stderr.Fd())
}

type selfUpdateFlags struct {
	yes, latest, cont bool
	dir               string
}

func (a *app) selfUpdateCommand() *cobra.Command {
	var flags selfUpdateFlags
	cmd := &cobra.Command{
		Use:   "self-update [--yes] [--latest] [--dir DIR]",
		Short: "Updates doup to its latest release, then upgrades the plugins of the repo config.",
		Long: "Updates doup to its latest GitHub release, then upgrades the plugins of the repo config found at, or above,\n" +
			"the current dir (or DIR).\n\n" +
			"A release is only installed when it's newer than this doup, & never over a development build. Its archive\n" +
			"is checked against GitHub's digest & its build provenance verified (a SLSA provenance of that archive,\n" +
			"signed for a GitHub Actions workflow of doup's repo & recorded in a public transparency log) before it's\n" +
			"unpacked. The new doup is proven with --version, then swapped in where this one is, atomically.\n\n" +
			"The plugins are then upgraded by the new doup: every image plugin is resolved again, as\n" +
			"doup lock --upgrade does, & a range that doesn't reach its image's newest release is reported, &\n" +
			"raised to a caret range on it with --latest. Without a repo config there's nothing to upgrade.\n\n" +
			"doup asks before replacing itself & before writing doup.yaml or doup.lock. --yes doesn't ask, & is needed\n" +
			"when stdin or stderr isn't a terminal. GITHUB_TOKEN (else GH_TOKEN) is sent to GitHub's API, when set, to\n" +
			"lift its rate limit.",
		Example: "  doup self-update\n  doup self-update --yes\n  doup self-update --latest\n" +
			"  doup self-update --dir ../app",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.selfUpdate(cmd.Context(), flags)
		},
	}
	cmd.Flags().BoolVarP(&flags.yes, "yes", "y", false, "answer yes to every question, so nothing is asked")
	cmd.Flags().BoolVar(&flags.latest, "latest", false,
		"raise each plugin range that doesn't reach its image's newest release to a caret range on it")
	cmd.Flags().StringVar(&flags.dir, "dir", "",
		"look for the repo config in DIR & its parents, up to the repo's root (default: the current dir)")
	cmd.Flags().BoolVar(&flags.cont, "continue", false, "only upgrade the plugins, as the doup handed over to")
	_ = cmd.Flags().MarkHidden("continue")
	return cmd
}

// selfUpdateStatusWidth fits the longest status, `up to date`, & the gap after it.
const selfUpdateStatusWidth = len("up to date") + 2

func (a *app) selfUpdate(ctx context.Context, flags selfUpdateFlags) error {
	if !flags.yes && !a.terminal() {
		return errors.New("invalid usage: doup self-update asks before changing anything, so needs stdin & stderr " +
			"to be a terminal: --yes doesn't ask")
	}
	if !flags.cont {
		handedOver, err := a.updateDoup(ctx, flags)
		if err != nil || handedOver {
			return err
		}
	}
	return a.upgradePlugins(ctx, flags)
}

// progressLine writes a progress line to stderr, unless progress is silenced.
func (a *app) progressLine(format string, args ...any) {
	if a.showProgress() {
		_, _ = fmt.Fprintln(a.stderr, a.secrets.mask("doup: "+fmt.Sprintf(format, args...)))
	}
}

// reportLine writes a line of the report to stdout.
func (a *app) reportLine(status, text string) {
	var b strings.Builder
	writeReportLine(&b, selfUpdateStatusWidth, status, 0, "", text)
	writeMasked(a.stdout, a.outProfile, a.secrets, b.String())
}

// updateDoup updates doup to its latest release, when it's newer, & hands over to the new doup, reporting whether it
// did, in which case the new doup has upgraded the plugins.
func (a *app) updateDoup(ctx context.Context, flags selfUpdateFlags) (bool, error) {
	exe, err := a.executable()
	if err != nil {
		return false, err
	}
	token := a.getenv("GITHUB_TOKEN")
	if token == "" {
		token = a.getenv("GH_TOKEN")
	}
	a.secrets.add(token)
	updater := a.newSelfUpdater(doupselfupdate.Options{Token: token, UserAgent: "doup/" + version})
	updater.CleanUp(exe)

	a.progressLine("checking for a newer doup than %s", version)
	release, err := updater.Latest(ctx)
	if err != nil {
		return false, err
	}
	if doupselfupdate.IsDevelopment(version) {
		a.reportLine(styleFaint.Render("dev build"), fmt.Sprintf(
			"doup %s is a development build, so isn't updated (the latest release is %s)", version, release.Version))
		return false, nil
	}
	if !release.Version.GreaterThan(semver.MustParse(version)) {
		a.reportLine("up to date", fmt.Sprintf("doup %s is up to date", version))
		return false, nil
	}
	if release.Asset == nil {
		a.reportLine(styleFaint.Render("no archive"), fmt.Sprintf("doup %s has no archive for %s-%s, see %s",
			release.Version, runtime.GOOS, runtime.GOARCH, release.URL))
		return false, nil
	}

	if err := updater.CheckWritable(exe); err != nil {
		return false, fmt.Errorf("%w: %s", err, release.URL)
	}
	manager := updater.ManagedBy(exe)
	if manager != "" {
		warning := fmt.Sprintf("%s looks installed by %s, which won't know doup was updated: updating doup "+
			"through %s may be better", exe, manager, manager)
		if flags.yes {
			a.logger.Warn(warning)
		} else {
			// The warning explains the question's default, so like the question it's shown whatever the log level.
			_, _ = fmt.Fprintln(a.stderr, a.secrets.mask("warning: "+warning))
		}
	}
	if !flags.yes {
		yes, err := a.ask(ctx, fmt.Sprintf("Update doup %s to %s at %s?", version, release.Version, exe), manager == "")
		if err != nil {
			return false, err
		}
		if !yes {
			a.reportLine("kept", fmt.Sprintf("doup %s, kept as it is (%s is out)", version, release.Version))
			return false, nil
		}
	}

	a.progressLine("downloading %s (%.1f MB)", release.Asset.Name, float64(release.Asset.Size)/1e6)
	archive, err := updater.Download(ctx, release.Asset, nil)
	if err != nil {
		return false, err
	}
	a.progressLine("verifying the build provenance of %s", release.Asset.Name)
	if err := updater.Verify(ctx, archive); err != nil {
		return false, fmt.Errorf("refusing to install %s: %w", release.Asset.Name, err)
	}
	executable, err := updater.Unpack(release.Asset, archive)
	if err != nil {
		return false, err
	}
	newVersion := release.Version.String()
	if err := updater.Install(ctx, exe, executable, newVersion); err != nil {
		return false, err
	}
	a.reportLine(styleDone.Render("updated"), fmt.Sprintf("doup %s → %s at %s", version, newVersion, exe))

	return true, a.handOverTo(ctx, exe, newVersion)
}

// handOverTo runs the new doup at exe with this doup's arguments plus `--continue`, to upgrade the plugins, once it's
// checked the new doup accepts them.
func (a *app) handOverTo(ctx context.Context, exe, newVersion string) error {
	args := append(slices.Clone(a.args), "--continue")
	notUpgraded := func(err error) error {
		return fmt.Errorf("doup was updated to %s, but the plugins weren't upgraded, as the new doup didn't take "+
			"over (%w): run `doup self-update` again", newVersion, err)
	}
	if err := a.probe(ctx, exe, args); err != nil {
		return notUpgraded(err)
	}
	a.flush()
	err := a.handOver(exe, args)
	if exit := (*exitError)(nil); err != nil && !errors.As(err, &exit) {
		return notUpgraded(err)
	}
	return err
}

// upgradePlugins upgrades the plugins of the repo config, asking first unless there's nothing to write or --yes.
func (a *app) upgradePlugins(ctx context.Context, flags selfUpdateFlags) error {
	a.progressLine("checking the plugins of the repo config")
	plan, err := a.planUpgrade(ctx, doupcore.UpgradeOptions{
		StartDir: flags.dir, Latest: flags.latest, Version: version, Logger: a.logger,
	})
	if noConfig := (*doupcore.NoConfigError)(nil); errors.As(err, &noConfig) {
		dir := noConfig.StartDir
		if abs, absErr := filepath.Abs(dir); absErr == nil {
			dir = abs
		}
		writeMasked(a.stdout, a.outProfile, a.secrets,
			fmt.Sprintf("no repo config at or above %s, so no plugins to upgrade\n", dir))
		return nil
	}
	if err != nil {
		return err
	}

	planned := plan.Report()
	if !flags.yes && (planned.ConfigChanged || planned.LockChanged) {
		var b strings.Builder
		writeUpgradeEntries(&b, planned)
		var files []string
		for _, f := range []struct {
			changed bool
			path    string
		}{{planned.ConfigChanged, planned.ConfigPath}, {planned.LockChanged, planned.LockPath}} {
			if f.changed {
				fmt.Fprintf(&b, "would write %s\n", f.path)
				files = append(files, f.path)
			}
		}
		writeMasked(a.stderr, a.errProfile, a.secrets, b.String())
		yes, err := a.ask(ctx, "Write "+strings.Join(files, " & ")+"?", true)
		if err != nil {
			return err
		}
		if !yes {
			writeMasked(a.stdout, a.outProfile, a.secrets, "left the plugins as they were\n")
			return nil
		}
	}

	report, err := plan.Apply()
	if err != nil {
		return err
	}
	var b strings.Builder
	writeUpgradeEntries(&b, report)
	b.WriteString(upgradeFileLine(report.ConfigWritten, report.ConfigPath))
	b.WriteString(upgradeFileLine(report.LockWritten, report.LockPath))
	writeMasked(a.stdout, a.outProfile, a.secrets, b.String())
	return nil
}

// writeUpgradeEntries writes a line per locked plugin, kept ones included, in the line format `doup lock` uses, plus a
// line for a raised range or a newer release outside its range, & a line per removed entry. Unlike `doup lock`, it
// lists
// kept plugins, as their rows carry the note of a newer release outside the range.
func writeUpgradeEntries(b *strings.Builder, report *doupcore.UpgradeReport) {
	nameWidth := 0
	for _, plugin := range report.Plugins {
		nameWidth = max(nameWidth, len(plugin.Name))
	}
	for _, plugin := range report.Plugins {
		status := plugin.Status.String()
		if plugin.Status != doupcore.LockKept {
			status = styleDone.Render(status)
		}
		text := fmt.Sprintf("%s:%s@%s", plugin.Image, plugin.Tag, plugin.Digest)
		if plugin.Status == doupcore.LockUpgraded && plugin.FromTag != "" && plugin.FromTag != plugin.Tag {
			text += styleFaint.Render(" (from " + plugin.FromTag + ")")
		}
		writeReportLine(b, selfUpdateStatusWidth, status, nameWidth, plugin.Name, text)
		if plugin.Use != plugin.FromUse {
			writeReportLine(b, selfUpdateStatusWidth, "", nameWidth, "",
				fmt.Sprintf("use %s → %s", plugin.FromUse, plugin.Use))
		}
		if plugin.NewerRelease != "" {
			writeReportLine(b, selfUpdateStatusWidth, "", nameWidth, "", styleUpdate.Render(fmt.Sprintf(
				"%s is outside %s, --latest upgrades to it", plugin.NewerRelease, rangeOf(plugin.Use))))
		}
	}
	for _, removed := range report.Removed {
		writeReportLine(b, selfUpdateStatusWidth, styleFaint.Render("removed"), nameWidth, "", removed)
	}
}

// rangeOf is the range after a `use`'s last `@`.
func rangeOf(use string) string {
	return use[strings.LastIndex(use, "@")+1:]
}

func upgradeFileLine(written bool, path string) string {
	if written {
		return fmt.Sprintf("wrote %s\n", path)
	}
	return fmt.Sprintf("%s is up to date\n", path)
}
