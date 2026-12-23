package main

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

type lockFlags struct {
	upgrade bool
	dir     string
}

func (a *app) lockCommand() *cobra.Command {
	var flags lockFlags
	cmd := &cobra.Command{
		Use:   "lock [NAME...] [--upgrade] [--dir DIR]",
		Short: "Pins the image plugins of the repo config to a tag & digest in doup.lock.",
		Long: "Pins the image plugins of the repo config found at, or above, the current dir (or DIR) to a tag & digest\n" +
			"in the doup.lock beside it, which should be committed. doup update only ever runs what doup.lock pins.\n\n" +
			"Plugins already locked are kept as they are, new ones are resolved (a range to its highest matching tag,\n" +
			"a tag to its digest) & entries no plugin uses any more are removed. --upgrade re-resolves every plugin,\n" +
			"or only the plugins NAMEd. The repo config is read as written, ignoring env overrides, & never changed.\n\n" +
			"Registry credentials come from the docker config, as `docker login` writes them; without any, registries\n" +
			"are used anonymously.",
		Example: "  doup lock\n  doup lock --upgrade\n  doup lock --upgrade go github\n  doup lock --dir ../app",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 && !flags.upgrade {
				return fmt.Errorf("invalid argument %q: plugin names are only accepted with --upgrade", args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.lock(cmd, flags, args)
		},
	}
	cmd.Flags().BoolVar(&flags.upgrade, "upgrade", false,
		"resolve every plugin again, or only the plugins NAMEd, even when already locked")
	cmd.Flags().StringVar(&flags.dir, "dir", "",
		"look for the repo config in DIR & its parents, up to the repo's root (default: the current dir)")
	return cmd
}

func (a *app) lock(cmd *cobra.Command, flags lockFlags, names []string) error {
	report, err := a.runLock(cmd.Context(), doupcore.LockOptions{
		StartDir:   flags.dir,
		Upgrade:    names,
		UpgradeAll: flags.upgrade && len(names) == 0,
		Version:    version,
		Logger:     a.logger,
	})
	if err != nil {
		return err
	}
	writeLockReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}

// lockStatusWidth fits the longest status, `upgraded`, & the gap after it.
const lockStatusWidth = len("upgraded") + 2

// writeLockReport writes what locking did to w: each plugin it added or upgraded, each removed entry & what became of
// the file. Plugins whose entry was kept aren't listed, as nothing changed for them: doup.lock records every pin.
func writeLockReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.LockReport) {
	var b strings.Builder
	writeLockEntries(&b, report, lockStatusWidth)
	b.WriteString(lockFileLine(report))
	writeMasked(w, profile, s, b.String())
}

// writeLockEntries writes a line per plugin added or upgraded & per removed entry, its status padded to statusWidth.
// Kept plugins are left out, & the name column is only as wide as the names it writes.
func writeLockEntries(b *strings.Builder, report *doupcore.LockReport, statusWidth int) {
	var changed []doupcore.LockedPlugin
	nameWidth := 0
	for _, plugin := range report.Plugins {
		if plugin.Status == doupcore.LockKept {
			continue
		}
		changed = append(changed, plugin)
		nameWidth = max(nameWidth, len(plugin.Name))
	}
	for _, plugin := range changed {
		writeReportLine(b, statusWidth, styleDone.Render(plugin.Status.String()), nameWidth, plugin.Name,
			fmt.Sprintf("%s:%s@%s", plugin.Image, plugin.Tag, plugin.Digest))
	}
	for _, removed := range report.Removed {
		writeReportLine(b, statusWidth, styleFaint.Render("removed"), nameWidth, "", removed)
	}
}

// lockFileLine is the report's last line, saying what became of the lock file.
func lockFileLine(report *doupcore.LockReport) string {
	switch {
	case report.Written:
		return fmt.Sprintf("wrote %s\n", report.Path)
	case len(report.Plugins) == 0 && len(report.Removed) == 0:
		return "no plugins to lock\n"
	default:
		return fmt.Sprintf("%s is up to date\n", report.Path)
	}
}

// editFileLine is the last line of `doup add`'s & `doup remove`'s report once they wrote the config at configPath,
// saying so together with what became of the lock file, eg: `wrote /repo/doup.yaml & /repo/doup.lock`.
func editFileLine(configPath string, lock *doupcore.LockReport) string {
	if lock.Written {
		return fmt.Sprintf("wrote %s & %s\n", configPath, lock.Path)
	}
	return fmt.Sprintf("wrote %s, %s", configPath, lockFileLine(lock))
}

// writeReportLine writes an indented line of a status, padded to statusWidth, a name, padded to nameWidth, & text.
func writeReportLine(b *strings.Builder, statusWidth int, status string, nameWidth int, name, text string) {
	fmt.Fprintf(b, "  %s%s", status, strings.Repeat(" ", statusWidth-lipgloss.Width(status)))
	if nameWidth > 0 {
		fmt.Fprintf(b, "%-*s  ", nameWidth, name)
	}
	fmt.Fprintf(b, "%s\n", text)
}

// writeMasked writes a report to w, its secrets masked, in the colours profile allows.
func writeMasked(w io.Writer, profile colorprofile.Profile, s *secrets, text string) {
	_, _ = io.WriteString(&colorprofile.Writer{Forward: w, Profile: profile}, s.mask(text))
}
