package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

type removeFlags struct {
	dir    string
	dryRun bool
}

func (a *app) removeCommand() *cobra.Command {
	var flags removeFlags
	cmd := &cobra.Command{
		Use:   "remove PLUGIN... [--dir DIR] [--dry-run]",
		Short: "Removes ecosystem plugins from the repo config & drops them from doup.lock.",
		Long: "Removes ecosystem plugins from the repo config found at, or above, the current dir (or DIR), then locks\n" +
			"the whole edited config into the doup.lock beside it, as doup lock does.\n\n" +
			"Each PLUGIN is an ecosystem's name as the config names it (its id, or the name derived from its use,\n" +
			"eg: go), or a plugin reference without a version, matched by image or script path. A script path is\n" +
			"read from the config's dir, as a use is. A PLUGIN that matches no ecosystem is reported as not present.\n" +
			"A PLUGIN with a tag, range or digest, the platform, an image more than one ecosystem uses & removing the\n" +
			"last ecosystem are rejected. Everything is checked & resolved before either file is written, so a\n" +
			"failure changes nothing. The config keeps its comments & is read as written, ignoring env overrides.\n\n" +
			"Registry credentials come from the docker config, as `docker login` writes them; without any, registries\n" +
			"are used anonymously. They're only needed when another plugin isn't locked yet.",
		Example: "  doup remove go\n  doup remove go-frontend ./.doup/ecosystems/apm.ts\n  doup remove go --dry-run\n" +
			"  doup remove go --dir ../app",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.remove(cmd, flags, args)
		},
	}
	cmd.Flags().StringVar(&flags.dir, "dir", "",
		"look for the repo config in DIR & its parents, up to the repo's root (default: the current dir)")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false,
		"resolve everything & report what would be removed & locked, without writing any file")
	return cmd
}

func (a *app) remove(cmd *cobra.Command, flags removeFlags, plugins []string) error {
	report, err := a.runRemove(cmd.Context(), doupcore.RemoveOptions{
		StartDir: flags.dir,
		Plugins:  plugins,
		DryRun:   flags.dryRun,
		Version:  version,
		Logger:   a.logger,
	})
	if err != nil {
		return err
	}
	writeRemoveReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}

// removeStatusWidth fits the longest status, `would remove`, & the gap after it.
const removeStatusWidth = len("would remove") + 2

// writeRemoveReport writes what removing did to w: each plugin asked for, the lock's added, upgraded & removed
// entries, & last one line saying what became of both files.
func writeRemoveReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.RemoveReport) {
	nameWidth := 0
	for _, plugin := range report.Plugins {
		nameWidth = max(nameWidth, len(plugin.Name))
	}

	var b strings.Builder
	for _, plugin := range report.Plugins {
		if plugin.Status == doupcore.RemoveNotPresent {
			// Without a `use`, the line ends at the name.
			writeReportLine(&b, removeStatusWidth, plugin.Status.String(), 0, "", plugin.Name)
			continue
		}
		status := plugin.Status.String()
		if report.DryRun {
			status = "would remove"
		}
		writeReportLine(&b, removeStatusWidth, styleDone.Render(status), nameWidth, plugin.Name, plugin.Use)
	}
	switch {
	case report.Lock == nil:
		fmt.Fprintf(&b, "%s is unchanged\n", report.ConfigPath)
	case report.DryRun:
		writeLockEntries(&b, report.Lock, removeStatusWidth)
		b.WriteString("dry run: nothing written\n")
	default:
		// Outside a dry run, Lock is only set once the config was written.
		writeLockEntries(&b, report.Lock, removeStatusWidth)
		b.WriteString(editFileLine(report.ConfigPath, report.Lock))
	}
	writeMasked(w, profile, s, b.String())
}
