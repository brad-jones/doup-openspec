package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
	"golang.org/x/net/html"
)

func (p *plugin) notes(ctx context.Context, g *dependency, to string) ([]sdk.EcosystemReleaseNote, error) {
	if !g.advances(to) {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid release interval", nil)
	}
	if language(g.Name) {
		return p.goNotes(ctx, g.CurrentVersion, to)
	}
	if !semver.IsValid(to) {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid module release", nil)
	}
	byVersion := map[string]sdk.EcosystemReleaseNote{}
	for name := g.Name; name != ""; name = successor(name) {
		tags, err := p.tags(ctx, name)
		if err != nil {
			return nil, err
		}
		last := module.Check(name, to) == nil
		if last && module.IsPseudoVersion(to) && !slices.Contains(tags, to) {
			tags = append(tags, to)
		}
		for _, v := range tags {
			if semver.Compare(v, g.CurrentVersion) <= 0 || semver.Compare(v, to) > 0 {
				continue
			}
			byVersion[v] = sdk.EcosystemReleaseNote{Version: v, URL: "https://pkg.go.dev/" + name + "@" + v}
		}
		if last {
			break
		}
		if !g.canMigrate() {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "cannot migrate a replacement", nil)
		}
	}
	if _, ok := byVersion[to]; !ok {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "unknown target release", nil)
	}
	out := make([]sdk.EcosystemReleaseNote, 0, len(byVersion))
	for _, n := range byVersion {
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b sdk.EcosystemReleaseNote) int { return semver.Compare(a.Version, b.Version) })
	return out, nil
}

func (p *plugin) goNotes(ctx context.Context, from, to string) ([]sdk.EcosystemReleaseNote, error) {
	all, err := p.releases(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(all, to) {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "unknown Go release", nil)
	}
	var history *html.Node
	var notes []sdk.EcosystemReleaseNote
	for _, v := range all {
		if compare("go", v, from) <= 0 || compare("go", v, to) > 0 {
			continue
		}
		patch := strings.Count(v, ".") == 2 && !strings.HasSuffix(v, ".0")
		addr := goSite + "/doc/devel/release"
		if !patch {
			addr = goSite + "/doc/go" + strings.TrimSuffix(v, ".0")
		}
		root := history
		if !patch || root == nil {
			data, err := p.get(ctx, addr)
			if err != nil && !errors.Is(err, sdk.ErrNotFound) {
				return nil, err
			}
			root, err = html.Parse(strings.NewReader(string(data)))
			if err != nil {
				return nil, sdk.NewError(sdk.ErrInvalidResponse, "reading Go notes", err)
			}
			if patch {
				history = root
			}
			if len(data) > 0 && !slices.ContainsFunc(slices.Collect(root.Descendants()), func(n *html.Node) bool {
				return n.Type == html.ElementNode && (n.Data == "article" || n.Data == "main")
			}) {
				return nil, sdk.NewError(sdk.ErrInvalidResponse, "unexpected Go history page", nil)
			}
		}
		if patch {
			addr += "#go" + v
		}
		note := sdk.EcosystemReleaseNote{Version: v, URL: addr}
		for n := range root.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			if patch {
				if !slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "id" && a.Val == "go"+v }) {
					continue
				}
			} else if n.Data != "article" {
				continue
			}
			var content strings.Builder
			for node := range n.Descendants() {
				if node.Type == html.TextNode && node.Parent.Data != "script" && node.Parent.Data != "style" {
					content.WriteString(node.Data)
					content.WriteByte(' ')
				}
			}
			if body := strings.Join(strings.Fields(content.String()), " "); body != "" {
				note.Body = new(truncate(body, note.URL, false))
			}
			break
		}
		notes = append(notes, note)
	}
	return notes, nil
}

type repository struct{ owner, name, dir string }

func (p *plugin) repository(ctx context.Context, name, v string) (repository, error) {
	base, _, _ := module.SplitPathVersion(name)
	parts := strings.Split(base, "/")
	if len(parts) >= 3 && strings.EqualFold(parts[0], "github.com") {
		return repository{parts[1], parts[2], strings.Join(parts[3:], "/")}, nil
	}
	if len(parts) >= 3 && parts[0] == "golang.org" && parts[1] == "x" {
		return repository{"golang", parts[2], strings.Join(parts[3:], "/")}, nil
	}
	data, err := p.metadata(ctx, name, v, ".info")
	if errors.Is(err, sdk.ErrNotFound) {
		return repository{}, nil
	}
	if err != nil {
		return repository{}, err
	}
	var info struct{ Origin struct{ URL, Subdir string } }
	if err := json.Unmarshal(data, &info); err != nil {
		return repository{}, sdk.NewError(sdk.ErrInvalidResponse, "invalid module origin", err)
	}
	u, err := url.Parse(info.Origin.URL)
	if err != nil {
		return repository{}, sdk.NewError(sdk.ErrInvalidResponse, "invalid source URL", nil)
	}
	parts = strings.Split(strings.Trim(u.Path, "/"), "/")
	if u.Hostname() != "github.com" || len(parts) != 2 {
		return repository{}, nil
	}
	return repository{parts[0], strings.TrimSuffix(parts[1], ".git"), info.Origin.Subdir}, nil
}

// maxNoteBody caps one version's notes, in bytes.
const maxNoteBody = 16 << 10

// truncate shortens a body to maxNoteBody, or any body known to be incomplete, & links to the full notes.
func truncate(body, link string, incomplete bool) string {
	if len(body) <= maxNoteBody && !incomplete {
		return body
	}
	cut := body
	if len(cut) > maxNoteBody {
		cut = cut[:maxNoteBody]
	}
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i]
	}
	cut = strings.ToValidUTF8(cut, "")
	return strings.TrimSpace(cut) + "\n\n[See the full release notes](" + link + ")"
}

var validRepo = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$`)
