package main

import (
	"strings"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// The marks a report line starts with: something happened, nothing happened, or something would happen in a dry run.
const (
	markDone    = "✔"
	markSame    = "○"
	markPlanned = "●"
)

// shortDigestLength is how many hex digits of a digest a pin shows, Docker's short id length.
const shortDigestLength = 12

// lineKind is what a report line says happened, which picks its mark & style.
type lineKind int

const (
	lineDone lineKind = iota
	lineSame
	linePlanned
)

// writeLine writes a report line, `<mark> <Verb> <subject>[ (<pin>)][, <note>]`. The mark & verb take the line's style,
// the subject & pin are plain & a note is faint.
func writeLine(b *strings.Builder, kind lineKind, verb, subject, pin, note string) {
	mark, style := markDone, styleDone
	switch kind {
	case lineSame:
		mark, style = markSame, styleFaint
	case linePlanned:
		mark, style = markPlanned, styleFaint
	}
	b.WriteString(style.Render(mark+" "+verb) + " " + subject)
	if pin != "" {
		b.WriteString(" (" + pin + ")")
	}
	if note != "" {
		b.WriteString(styleFaint.Render(", " + note))
	}
	b.WriteString("\n")
}

// writeSentence writes a report line that is a sentence of its own, eg: `Dry run: nothing written`.
func writeSentence(b *strings.Builder, text string) {
	b.WriteString(text + "\n")
}

// shortDigest is digest cut to its algorithm & the first 12 hex digits of its hash, eg: `sha256:9122a7bd9c35`. A hash
// that is already that short is left whole.
func shortDigest(digest string) string {
	algorithm, hash, ok := strings.Cut(digest, ":")
	if !ok {
		algorithm, hash = "", digest
	}
	if len(hash) > shortDigestLength {
		hash = hash[:shortDigestLength]
	}
	if algorithm == "" {
		return hash
	}
	return algorithm + ":" + hash
}

// pinOf is a lock entry's pin as a report shows it: `<image>:<tag>@<short digest>`.
func pinOf(image, tag, digest string) string {
	return image + ":" + tag + "@" + shortDigest(digest)
}

// changeLine is the kind & verb of a line for a change: done, eg: `Added`, or in a dry run what would happen, eg:
// `Would add`.
func changeLine(done, planned string, dryRun bool) (lineKind, string) {
	if dryRun {
		return linePlanned, planned
	}
	return lineDone, done
}

// lockedSubject is a locked plugin's subject: its `use`, with `as <id>` when its id isn't the name its `use` gives.
func lockedSubject(plugin doupcore.LockedPlugin) string {
	if plugin.ID != "" {
		return plugin.Use + " as " + plugin.ID
	}
	return plugin.Use
}

// writeLockedLine writes the line of a locked plugin, as `doup lock` reports it.
func writeLockedLine(b *strings.Builder, plugin doupcore.LockedPlugin, dryRun bool) {
	kind, verb := lineSame, "Kept"
	switch plugin.Status {
	case doupcore.LockAdded:
		kind, verb = changeLine("Added", "Would add", dryRun)
	case doupcore.LockUpgraded:
		// No dry run upgrades today (add & remove never do), but the line covers every status.
		kind, verb = changeLine("Upgraded", "Would upgrade", dryRun)
	}
	writeLine(b, kind, verb, lockedSubject(plugin), pinOf(plugin.Image, plugin.Tag, plugin.Digest), "")
}

// writeRemovedEntryLine writes the line of a removed lock entry, as `doup lock` reports it: named as a `use` would
// name its image, with its range or tag.
func writeRemovedEntryLine(b *strings.Builder, entry doupcore.LockRemoved, dryRun bool) {
	subject := entry.Name + ":" + entry.Tag
	if entry.Requirement != "" {
		subject = entry.Name + "@" + entry.Requirement
	}
	kind, verb := changeLine("Removed", "Would remove", dryRun)
	writeLine(b, kind, verb, subject, pinOf(entry.Image, entry.Tag, entry.Digest), "")
}
