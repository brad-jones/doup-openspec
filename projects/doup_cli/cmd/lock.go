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

// writeLockReport writes what locking did to w: each locked plugin, each removed entry & what became of the file.
func writeLockReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.LockReport) {
	nameWidth := 0
	for _, plugin := range report.Plugins {
		nameWidth = max(nameWidth, len(plugin.Name))
	}
	entry := func(b *strings.Builder, status, name, text string) {
		fmt.Fprintf(b, "  %s%s", status, strings.Repeat(" ", lockStatusWidth-lipgloss.Width(status)))
		if nameWidth > 0 {
			fmt.Fprintf(b, "%-*s  ", nameWidth, name)
		}
		fmt.Fprintf(b, "%s\n", text)
	}

	var b strings.Builder
	for _, plugin := range report.Plugins {
		status := plugin.Status.String()
		if plugin.Status != doupcore.LockKept {
			status = styleDone.Render(status)
		}
		entry(&b, status, plugin.Name, fmt.Sprintf("%s:%s@%s", plugin.Image, plugin.Tag, plugin.Digest))
	}
	for _, removed := range report.Removed {
		entry(&b, styleFaint.Render("removed"), "", removed)
	}
	switch {
	case report.Written:
		fmt.Fprintf(&b, "wrote %s\n", report.Path)
	case len(report.Plugins) == 0 && len(report.Removed) == 0:
		b.WriteString("no plugins to lock\n")
	default:
		fmt.Fprintf(&b, "%s is up to date\n", report.Path)
	}
	_, _ = io.WriteString(&colorprofile.Writer{Forward: w, Profile: profile}, s.mask(b.String()))
}
