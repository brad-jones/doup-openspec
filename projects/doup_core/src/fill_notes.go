package src

import (
	"context"
	"slices"
	"strings"
	"sync"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// fillNotes fills in the notes an update's ecosystem returned without a body (null or blank) from its notes plugins:
// it asks the ecosystem where they are, once, then each source's notes plugin, once, for only the versions it was asked
// for & that no earlier source covers. A note with a body is never sent nor replaced. Nothing here fails: a failure
// leaves its versions without notes & is logged, as a warning unless the ecosystem doesn't implement resolveSources.
func (p *repo) fillNotes(ctx context.Context, u *PlannedUpdate, notes []doupplugin.EcosystemReleaseNote) {
	var missing []string
	empty := map[string][]int{}
	for i, note := range notes {
		if hasBody(note) {
			continue
		}
		if _, seen := empty[note.Version]; !seen {
			missing = append(missing, note.Version)
		}
		empty[note.Version] = append(empty[note.Version], i)
	}
	if len(missing) == 0 {
		return
	}

	e := p.ecosystem(u.Plugin)
	var sources []doupplugin.ReleaseSource
	err := p.pluginCalls.with(ctx, func() (err error) {
		sources, err = e.container.ResolveSources(ctx, u.Dependency, missing)
		return err
	})
	switch {
	case isUnsupported(err):
		p.logger.DebugContext(ctx, "the ecosystem can't say where its missing release notes are",
			"plugin", u.Plugin, "dependency", u.Dependency.Name)
		return
	case err != nil:
		p.logger.WarnContext(ctx, "couldn't resolve where the missing release notes are, they are left out",
			"plugin", u.Plugin, "dependency", u.Dependency.Name, "error", err)
		return
	}

	// Each source keeps only the versions asked for that no earlier source covers, & is skipped when none are left.
	covered := map[string]bool{}
	var kept []doupplugin.ReleaseSource
	for _, source := range sources {
		var versions []string
		for _, v := range source.Versions {
			if _, asked := empty[v]; asked && !covered[v] {
				covered[v] = true
				versions = append(versions, v)
			}
		}
		if len(versions) > 0 {
			source.Versions = versions
			kept = append(kept, source)
		}
	}

	found := make([]map[string]doupplugin.NotesReleaseNote, len(kept))
	var wg sync.WaitGroup
	for i, source := range kept {
		wg.Go(func() { found[i] = p.notesFrom(ctx, e, u, source) })
	}
	wg.Wait()
	for _, byVersion := range found {
		for v, note := range byVersion {
			for _, i := range empty[v] {
				notes[i].URL, notes[i].Body = note.URL, new(note.Body)
			}
		}
	}
}

// notesFrom are the notes a source's notes plugin finds, by version: only for the source's versions, the first for
// each, & none with a blank body.
func (p *repo) notesFrom(ctx context.Context, e *ecosystem, u *PlannedUpdate, source doupplugin.ReleaseSource,
) map[string]doupplugin.NotesReleaseNote {
	warn := func(msg string, err error) {
		p.logger.WarnContext(ctx, msg, "plugin", u.Plugin, "notes", source.Notes, "dependency", u.Dependency.Name,
			"error", err)
	}
	plugin, err := e.plugin.Notes(ctx, source.Notes)
	if err != nil {
		warn("couldn't start a notes plugin, its release notes are left out", err)
		return nil
	}
	var notes []doupplugin.NotesReleaseNote
	err = p.pluginCalls.with(ctx, func() (err error) {
		notes, err = plugin.FetchReleaseNotes(ctx, source.Source, source.Versions)
		return err
	})
	if err != nil {
		warn("couldn't fetch release notes from a notes plugin, they are left out", err)
		return nil
	}
	out := map[string]doupplugin.NotesReleaseNote{}
	for _, note := range notes {
		if _, dup := out[note.Version]; dup || !slices.Contains(source.Versions, note.Version) ||
			strings.TrimSpace(note.Body) == "" {
			continue
		}
		out[note.Version] = note
	}
	return out
}
