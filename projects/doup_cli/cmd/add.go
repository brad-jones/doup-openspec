package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/spf13/cobra"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

type addFlags struct {
	dir    string
	dryRun bool
}

func (a *app) addCommand() *cobra.Command {
	var flags addFlags
	cmd := &cobra.Command{
		Use:   "add PLUGIN... [--dir DIR] [--dry-run]",
		Short: "Adds ecosystem plugins to the repo config & locks them into doup.lock.",
		Long: "Adds ecosystem plugins to the repo config found at, or above, the current dir (or DIR), then locks the\n" +
			"whole edited config into the doup.lock beside it, as doup lock does.\n\n" +
			"Each PLUGIN is written as a plugin's use is: a short name for an official plugin (eg: go) or an image,\n" +
			"optionally with a tag, digest or range. One without any is pinned to a caret range on its highest\n" +
			"release, eg: go becomes go@^0.1.7. A plugin whose name or image the config already has is left alone.\n" +
			"Script plugins aren't supported yet. Everything is resolved before either file is written, so a\n" +
			"failure changes nothing. The config keeps its comments & is read as written, ignoring env overrides.\n\n" +
			"Registry credentials come from the docker config, as `docker login` writes them; without any, registries\n" +
			"are used anonymously.",
		Example: "  doup add go\n  doup add go@^0.2 ghcr.io/acme/doup-foo:1.0.0\n  doup add go --dry-run\n" +
			"  doup add go --dir ../app",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.add(cmd, flags, args)
		},
	}
	cmd.Flags().StringVar(&flags.dir, "dir", "",
		"look for the repo config in DIR & its parents, up to the repo's root (default: the current dir)")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false,
		"resolve everything & report what would be added & locked, without writing any file")
	return cmd
}

func (a *app) add(cmd *cobra.Command, flags addFlags, plugins []string) error {
	report, err := a.runAdd(cmd.Context(), doupcore.AddOptions{
		StartDir: flags.dir,
		Plugins:  plugins,
		DryRun:   flags.dryRun,
		Version:  version,
		Logger:   a.logger,
	})
	if err != nil {
		return err
	}
	writeAddReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}

// addStatusWidth fits the longest status, `would add`, & the gap after it.
const addStatusWidth = len("would add") + 2

// writeAddReport writes what adding did to w: each plugin asked for, the lock's added, upgraded & removed
// entries, & last one line saying what became of both files.
func writeAddReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.AddReport) {
	nameWidth := 0
	for _, plugin := range report.Plugins {
		nameWidth = max(nameWidth, len(plugin.Name))
	}

	var b strings.Builder
	for _, plugin := range report.Plugins {
		status := plugin.Status.String()
		if plugin.Status == doupcore.AddAdded {
			if report.DryRun {
				status = "would add"
			}
			status = styleDone.Render(status)
		}
		text := plugin.Use
		if plugin.NoVersionTags {
			text += "  " + styleFaint.Render("(no version tags, using latest)")
		}
		writeReportLine(&b, addStatusWidth, status, nameWidth, plugin.Name, text)
	}
	switch {
	case report.Lock == nil:
		fmt.Fprintf(&b, "%s is unchanged\n", report.ConfigPath)
	case report.DryRun:
		writeLockEntries(&b, report.Lock, addStatusWidth)
		b.WriteString("dry run: nothing written\n")
	default:
		// Outside a dry run, Lock is only set once the config was written.
		writeLockEntries(&b, report.Lock, addStatusWidth)
		b.WriteString(editFileLine(report.ConfigPath, report.Lock))
	}
	writeMasked(w, profile, s, b.String())
}
