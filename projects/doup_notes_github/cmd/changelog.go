package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// maxChangelog bounds how much of a changelog is read, in bytes. Newest entries come first by convention.
const maxChangelog = 16 << 20

const changelogFailedMsg = "failed to read the changelog"

// changelogNotes returns the notes of the wanted, normalized, versions that have a section in the changelogs of src:
// its
// directory's, then its repository's. It stops reading once every wanted version has a note.
func (p *plugin) changelogNotes(ctx context.Context, src source, wanted []string) (map[string]note, error) {
	found := map[string]note{}
	files := []string{"CHANGELOG.md"}
	if src.directory != "" {
		files = []string{src.directory + "/CHANGELOG.md", "CHANGELOG.md"}
	}
	for _, file := range files {
		var missing []string
		for _, v := range wanted {
			if _, ok := found[v]; !ok {
				missing = append(missing, v)
			}
		}
		if len(missing) == 0 {
			break
		}
		text, truncated, err := p.readFile(ctx, src, file)
		if err != nil {
			return nil, err
		}
		for v, n := range sections(text, truncated, missing, p.fileURL(src, file)) {
			found[v] = n
		}
	}
	return found, nil
}

// fileURL is where file of src's repository is on GitHub's web site, at src's ref, without an anchor.
func (p *plugin) fileURL(src source, file string) string {
	ref := "HEAD"
	if src.ref != "" {
		ref = escapePath(src.ref)
	}
	return p.cfg.serverURL + "/" + src.owner + "/" + src.name + "/blob/" + ref + "/" + escapePath(file)
}

// escapePath escapes every segment of a slash separated path.
func escapePath(path string) string {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}

// readFile reads file of src's repository at its ref, whatever its size, up to maxChangelog bytes. The file or the
// repository missing is no text. It reports whether the file was cut by the limit.
func (p *plugin) readFile(ctx context.Context, src source, file string) (string, bool, error) {
	target := "repos/" + url.PathEscape(src.owner) + "/" + url.PathEscape(src.name) + "/contents/" + escapePath(file)
	if src.ref != "" {
		target += "?ref=" + url.QueryEscape(src.ref)
	}
	req, err := p.gh.NewRequest(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", false, p.fail.fail(sdk.ErrInvalidInput, changelogFailedMsg, "the request can't be made: "+err.Error())
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	resp, err := p.gh.BareDo(req)
	if err != nil {
		if notFound(err) {
			return "", false, nil
		}
		return "", false, p.fail.githubError(changelogFailedMsg, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChangelog+1))
	if err != nil {
		return "", false, p.fail.fail(sdk.ErrHTTP, changelogFailedMsg, "reading the answer failed: "+err.Error())
	}
	if len(data) > maxChangelog {
		return strings.ToValidUTF8(string(data[:maxChangelog]), ""), true, nil
	}
	return string(data), false, nil
}

type heading struct {
	line, level int
	text        string
	anchor      string
}

var (
	atx         = regexp.MustCompile(`^(#{1,6})[ \t]+(.*)$`)
	fence       = regexp.MustCompile("^(`{3,}|~{3,})")
	linkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	punctuation = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
	words       = regexp.MustCompile("[^\\s\\[\\](),:*`]+")
)

// headings are the ATX headings of lines, outside fenced code, with the anchors GitHub gives them.
func headings(lines []string) []heading {
	var found []heading
	seen := map[string]int{}
	used := map[string]bool{}
	var open string
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		// Markdown allows up to three spaces of indentation before a fence or a heading, more is indented code.
		if len(line)-len(trimmed) > 3 || strings.HasPrefix(line, "\t") {
			continue
		}
		if m := fence.FindString(trimmed); m != "" {
			switch {
			case open == "":
				open = m
			// A closing fence is as long as the opening one, at least, & has nothing after it.
			case m[0] == open[0] && len(m) >= len(open) && strings.TrimSpace(trimmed[len(m):]) == "":
				open = ""
			}
			continue
		}
		if open != "" {
			continue
		}
		m := atx.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(m[2]), "#"))
		base := strings.ReplaceAll(
			punctuation.ReplaceAllString(strings.ToLower(linkTarget.ReplaceAllString(text, "]")), ""),
			" ",
			"-",
		)
		// GitHub numbers repeats of a heading, skipping any anchor that is already taken.
		n := seen[base]
		anchor := base
		if n > 0 {
			anchor = base + "-" + strconv.Itoa(n)
		}
		for used[anchor] {
			n++
			anchor = base + "-" + strconv.Itoa(n)
		}
		seen[base], used[anchor] = n+1, true
		found = append(found, heading{line: i, level: len(m[1]), text: text, anchor: anchor})
	}
	return found
}

// headingVersion is the first word of a heading that is a version, normalized, as in `[1.2.3] - 2024-01-31`, `v1.2.3`
// & `pkg@1.2.3`.
func headingVersion(text string) (string, bool) {
	for _, word := range words.FindAllString(text, -1) {
		if i := strings.LastIndex(word, "@"); i >= 0 {
			word = word[i+1:]
		}
		if v, ok := normalize(word); ok {
			return v, true
		}
	}
	return "", false
}

// sections returns a note for each of the wanted, normalized, versions that has a section in text. A section starts at
// the first heading naming the version & runs until the next heading of the same or a higher level. truncated says text
// is only the start of a larger changelog, so a section that runs to its end is incomplete. fileURL is the changelog's
// page, which each note links into, at its heading's anchor.
func sections(text string, truncated bool, wanted []string, fileURL string) map[string]note {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	found := map[string]note{}
	want := map[string]bool{}
	for _, v := range wanted {
		want[v] = true
	}
	all := headings(lines)
	for i, h := range all {
		v, ok := headingVersion(h.text)
		if !ok || !want[v] {
			continue
		}
		if _, done := found[v]; done {
			continue
		}
		end := len(lines)
		for _, next := range all[i+1:] {
			if next.level <= h.level {
				end = next.line
				break
			}
		}
		body := strings.TrimSpace(strings.Join(lines[h.line+1:end], "\n"))
		if body == "" {
			found[v] = note{}
			continue
		}
		link := fileURL + "#" + h.anchor
		found[v] = note{url: link, body: truncate(body, link, truncated && end == len(lines))}
	}
	for v, n := range found {
		if n.body == "" {
			delete(found, v)
		}
	}
	return found
}
