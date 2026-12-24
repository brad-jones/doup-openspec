package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// plain renders what write writes without styles, as a redirected standard output gets it.
func plain(write func(b *strings.Builder)) string {
	var b strings.Builder
	write(&b)
	var buf bytes.Buffer
	writeMasked(&buf, colorprofile.NoTTY, &secrets{}, b.String())
	return buf.String()
}

func TestWriteLineMarks(t *testing.T) {
	cases := map[string]struct {
		kind lineKind
		want string
	}{
		"done":    {lineDone, "✔ Added go@^0.1 (pin), note\n"},
		"same":    {lineSame, "○ Added go@^0.1 (pin), note\n"},
		"planned": {linePlanned, "● Added go@^0.1 (pin), note\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(
				t,
				tc.want,
				plain(func(b *strings.Builder) { writeLine(b, tc.kind, "Added", "go@^0.1", "pin", "note") }),
			)
		})
	}
	assert.Equal(
		t,
		"✔ Removed bun\n",
		plain(func(b *strings.Builder) { writeLine(b, lineDone, "Removed", "bun", "", "") }),
	)
}

func TestWriteLineStylesOnlyTheMarkVerbAndNote(t *testing.T) {
	var b strings.Builder
	writeLine(&b, lineDone, "Added", "go@^0.1", "pin", "note")
	var styled bytes.Buffer
	writeMasked(&styled, colorprofile.ANSI, &secrets{}, b.String())
	assert.NotEqual(t, "✔ Added go@^0.1 (pin), note\n", styled.String())
	assert.Equal(t, "✔ Added go@^0.1 (pin), note\n", ansiCodes.ReplaceAllString(styled.String(), ""))
	assert.Contains(t, styled.String(), "m go@^0.1 (pin)", "the subject & pin follow the styled mark & verb unstyled")
}

// Scenario: "Short digest".
func TestShortDigest(t *testing.T) {
	assert.Equal(t, "sha256:9122a7bd9c35",
		shortDigest("sha256:9122a7bd9c3588e4db34ada72c8eea8f8d561b3642b48565cd666b6c5c2bb1ec"))
	assert.Equal(t, "sha256:abc", shortDigest("sha256:abc"), "a short hash is left whole")
	assert.Equal(t, "9122a7bd9c35", shortDigest("9122a7bd9c3588e4"), "a digest without an algorithm keeps 12 digits")
	assert.Equal(t, goImage+":0.1.7@sha256:bbbbbbbbbbbb", pinOf(goImage, "0.1.7", digestB))
}

// Scenarios: "Added official plugin", "Plugin with an id" & "Upgraded".
func TestWriteLockedLine(t *testing.T) {
	plugin := doupcore.LockedPlugin{Name: "go", Use: "go@^0.1", Image: goImage, Tag: "0.1.7", Digest: digestB}
	line := func(status doupcore.LockStatus, id string, dryRun bool) string {
		p := plugin
		p.Status, p.ID = status, id
		return plain(func(b *strings.Builder) { writeLockedLine(b, p, dryRun) })
	}
	pin := " (" + goImage + ":0.1.7@sha256:bbbbbbbbbbbb)\n"
	assert.Equal(t, "✔ Added go@^0.1"+pin, line(doupcore.LockAdded, "", false))
	assert.Equal(t, "✔ Upgraded go@^0.1"+pin, line(doupcore.LockUpgraded, "", false))
	assert.Equal(t, "○ Kept go@^0.1"+pin, line(doupcore.LockKept, "", false))
	assert.Equal(t, "○ Kept go@^0.1 as go-frontend"+pin, line(doupcore.LockKept, "go-frontend", false))
	assert.Equal(t, "● Would add go@^0.1"+pin, line(doupcore.LockAdded, "", true))
	assert.Equal(t, "○ Kept go@^0.1"+pin, line(doupcore.LockKept, "", true), "a dry run keeps what it keeps")
}

// Scenarios: "Removed entry" & "Removed exact tag entry".
func TestWriteRemovedEntryLine(t *testing.T) {
	jsImage := "ghcr.io/brad-jones/doup-openspec/ecosystem-javascript"
	ranged := doupcore.LockRemoved{Name: "javascript", Image: jsImage, Requirement: "^0.1", Tag: "0.1.6", Digest: digestA}
	tagged := doupcore.LockRemoved{
		Name: "ghcr.io/acme/doup-foo", Image: "ghcr.io/acme/doup-foo", Tag: "latest", Digest: digestA,
	}
	line := func(entry doupcore.LockRemoved, dryRun bool) string {
		return plain(func(b *strings.Builder) { writeRemovedEntryLine(b, entry, dryRun) })
	}
	assert.Equal(t, "✔ Removed javascript@^0.1 ("+jsImage+":0.1.6@sha256:aaaaaaaaaaaa)\n", line(ranged, false))
	assert.Equal(t, "✔ Removed ghcr.io/acme/doup-foo:latest (ghcr.io/acme/doup-foo:latest@sha256:aaaaaaaaaaaa)\n",
		line(tagged, false))
	assert.Equal(t, "● Would remove javascript@^0.1 ("+jsImage+":0.1.6@sha256:aaaaaaaaaaaa)\n", line(ranged, true))
}
