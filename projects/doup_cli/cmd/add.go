package main

import (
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
			"release, eg: go becomes go@^0.1.7. A PLUGIN starting with ./ or ../ is a TypeScript script, read from\n" +
			"the config's dir, as a use is & as doup remove reads one, not from the current dir or DIR. It is added\n" +
			"as its path, cleaned, & never locked. A plugin whose name, image or script file the config already has\n" +
			"is left alone, but a script & another plugin of the same name are rejected: add one by hand with an id.\n" +
			"Python scripts aren't supported yet. Everything is resolved before either file is written, so a\n" +
			"failure changes nothing. The config keeps its comments & is read as written, ignoring env overrides.\n\n" +
			"Registry credentials come from the docker config, as `docker login` writes them; without any, registries\n" +
			"are used anonymously.",
		Example: "  doup add go\n  doup add go@^0.2 ghcr.io/acme/doup-foo:1.0.0\n  doup add ./.doup/ecosystems/apm.ts\n" +
			"  doup add go --dry-run\n  doup add go --dir ../app",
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
	logWritten(a.logger, report.Written, report.ConfigPath)
	if report.Lock != nil {
		logWritten(a.logger, report.Lock.Written, report.Lock.Path)
	}
	writeAddReport(a.stdout, a.outProfile, a.secrets, report)
	return nil
}

// writeAddReport writes what adding did to w: a line per plugin asked for, then a line per other change to the lock,
// as `doup lock` writes it. An added plugin's own lock entry is folded into its line, & kept entries get none.
func writeAddReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.AddReport) {
	locked := map[string]doupcore.LockedPlugin{}
	if report.Lock != nil {
		for _, plugin := range report.Lock.Plugins {
			locked[plugin.Name] = plugin
		}
	}

	var b strings.Builder
	added := map[string]bool{}
	for _, plugin := range report.Plugins {
		if plugin.Status == doupcore.AddPresent {
			writeLine(&b, lineSame, "Skipped", plugin.Use, "", "already present")
			continue
		}
		added[plugin.Name] = true
		pin, note := "", ""
		if entry, ok := locked[plugin.Name]; ok {
			pin = pinOf(entry.Image, entry.Tag, entry.Digest)
		}
		if plugin.NoVersionTags {
			note = "no version tags, using latest"
		}
		kind, verb := changeLine("Added", "Would add", report.DryRun)
		writeLine(&b, kind, verb, plugin.Use, pin, note)
	}
	if report.Lock != nil {
		for _, plugin := range report.Lock.Plugins {
			if plugin.Status != doupcore.LockKept && !added[plugin.Name] {
				writeLockedLine(&b, plugin, report.DryRun)
			}
		}
		for _, entry := range report.Lock.Removed {
			writeRemovedEntryLine(&b, entry, report.DryRun)
		}
		if report.DryRun {
			writeSentence(&b, "Dry run: nothing written")
		}
	}
	writeMasked(w, profile, s, b.String())
}
