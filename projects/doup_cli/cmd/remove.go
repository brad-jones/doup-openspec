package main

import (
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
	logWritten(a.logger, report.Written, report.ConfigPath)
	if report.Lock != nil {
		logWritten(a.logger, report.Lock.Written, report.Lock.Path)
	}
	writeRemoveReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}

// writeRemoveReport writes what removing did to w: a line per plugin asked for, then a line per other change to the
// lock, as `doup lock` writes it. A removed plugin's own lock entry is folded into its line, & kept entries get none.
func writeRemoveReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.RemoveReport) {
	var b strings.Builder
	own := map[string]bool{}
	for _, plugin := range report.Plugins {
		if plugin.Status == doupcore.RemoveNotPresent {
			writeLine(&b, lineSame, "Skipped", plugin.Requested, "", "not present")
			continue
		}
		if plugin.Entry != "" {
			own[plugin.Entry] = true
		}
		kind, verb := changeLine("Removed", "Would remove", report.DryRun)
		writeLine(&b, kind, verb, plugin.Name, "", "")
	}
	if report.Lock != nil {
		for _, plugin := range report.Lock.Plugins {
			if plugin.Status != doupcore.LockKept {
				writeLockedLine(&b, plugin, report.DryRun)
			}
		}
		for _, entry := range report.Lock.Removed {
			if !own[entry.Ref()] {
				writeRemovedEntryLine(&b, entry, report.DryRun)
			}
		}
		if report.DryRun {
			writeSentence(&b, "Dry run: nothing written")
		}
	}
	writeMasked(w, profile, s, b.String())
}
