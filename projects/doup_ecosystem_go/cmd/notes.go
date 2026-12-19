package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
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
	repos := map[string]map[string]sdk.EcosystemReleaseNote{}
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
			note, err := p.moduleNote(ctx, name, v, repos)
			if err != nil {
				return nil, err
			}
			byVersion[v] = note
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

func (p *plugin) githubClient() (*github.Client, error) {
	base := p.api + "/"
	client := *p.http
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	opts := []github.ClientOptionsFunc{github.WithHTTPClient(&client), github.WithURLs(&base, &base)}
	if p.token != "" {
		opts = append(opts, github.WithAuthToken(p.token))
	}
	c, err := github.NewClient(opts...)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidConfig, "invalid GitHub API settings", nil)
	}
	return c, nil
}

func ghFailure(resp *github.Response, err error) error {
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return nil
	}
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &mismatch) || (resp != nil && resp.StatusCode == 200) {
		return sdk.NewError(sdk.ErrInvalidResponse, "invalid GitHub release response", nil)
	}
	if resp != nil {
		return sdk.NewError(sdk.ErrHTTP, "GitHub release request: "+resp.Status, nil)
	}
	return sdk.NewError(sdk.ErrHTTP, "GitHub release request failed", nil)
}

func listNotes(ctx context.Context, c *github.Client, r repository) (map[string]sdk.EcosystemReleaseNote, error) {
	out := map[string]sdk.EcosystemReleaseNote{}
	opt := &github.ListOptions{PerPage: 100}
	for {
		releases, resp, err := c.Repositories.ListReleases(ctx, r.owner, r.name, opt)
		if err != nil {
			return out, ghFailure(resp, err)
		}
		if releases == nil {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, "expected GitHub releases", nil)
		}
		for _, rel := range releases {
			if rel == nil || rel.GetTagName() == "" {
				return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid release tag", nil)
			}
			if rel.GetDraft() || strings.TrimSpace(rel.GetBody()) == "" {
				continue
			}
			if rel.GetHTMLURL() == "" {
				return nil, sdk.NewError(sdk.ErrInvalidResponse, "missing release URL", nil)
			}
			out[rel.GetTagName()] = sdk.EcosystemReleaseNote{URL: rel.GetHTMLURL(), Body: new(rel.GetBody())}
		}
		if resp.NextPage == 0 {
			return out, nil
		}
		if resp.NextPage <= opt.Page {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid release pagination", nil)
		}
		opt.Page = resp.NextPage
	}
}

func (p *plugin) moduleNote(
	ctx context.Context,
	name, v string,
	repos map[string]map[string]sdk.EcosystemReleaseNote,
) (sdk.EcosystemReleaseNote, error) {
	note := sdk.EcosystemReleaseNote{Version: v, URL: "https://pkg.go.dev/" + name + "@" + v}
	r, err := p.repository(ctx, name, v)
	if err != nil || r.owner == "" {
		return note, err
	}
	if !validRepo.MatchString(r.owner) || !validRepo.MatchString(r.name) || strings.Contains(r.dir, "..") ||
		strings.HasPrefix(r.dir, "/") {
		return note, sdk.NewError(sdk.ErrInvalidResponse, "invalid GitHub origin", nil)
	}
	c, err := p.githubClient()
	if err != nil {
		return note, err
	}
	key := r.owner + "/" + r.name
	if _, ok := repos[key]; !ok {
		repos[key], err = listNotes(ctx, c, r)
		if err != nil {
			return note, err
		}
	}
	tag := path.Join(r.dir, strings.TrimSuffix(v, "+incompatible"))
	if rel, ok := repos[key][tag]; ok {
		rel.Version = v
		rel.Body = new(truncate(*rel.Body, rel.URL, false))
		return rel, nil
	}
	ref := tag
	if module.IsPseudoVersion(v) {
		ref, err = module.PseudoVersionRev(v)
		if err != nil {
			return note, sdk.NewError(sdk.ErrInvalidInput, "invalid pseudo-version", err)
		}
	}
	for _, file := range slices.Compact([]string{path.Join(r.dir, "CHANGELOG.md"), "CHANGELOG.md"}) {
		content, _, resp, err := c.Repositories.GetContents(
			ctx,
			r.owner,
			r.name,
			file,
			&github.RepositoryContentGetOptions{Ref: ref},
		)
		if err != nil {
			if failure := ghFailure(resp, err); failure != nil {
				return note, failure
			}
			continue
		}
		if content == nil || content.GetHTMLURL() == "" {
			return note, sdk.NewError(sdk.ErrInvalidResponse, "invalid changelog", nil)
		}
		var text string
		var incomplete bool
		if content.GetEncoding() == "none" {
			text, incomplete, err = rawContents(ctx, c, r, file, ref)
		} else {
			text, err = content.GetContent()
			if err != nil {
				err = sdk.NewError(sdk.ErrInvalidResponse, "decoding changelog", err)
			}
		}
		if err != nil {
			return note, err
		}
		if body, anchor := section(text, strings.TrimSuffix(v, "+incompatible")); body != "" {
			note.URL = content.GetHTMLURL() + "#" + anchor
			note.Body = new(truncate(body, note.URL, incomplete))
			break
		}
	}
	return note, nil
}

// maxChangelog bounds how much of an oversized changelog is read. Newest entries come first by convention.
const maxChangelog = 16 << 20

// maxNoteBody caps one version's notes, in bytes.
const maxNoteBody = 16 << 10

// rawContents fetches a file the contents API will not inline (over 1 MB) using the raw media type.
func rawContents(ctx context.Context, c *github.Client, r repository, file, ref string) (string, bool, error) {
	req, err := c.NewRequest(
		ctx,
		http.MethodGet,
		"repos/"+r.owner+"/"+r.name+"/contents/"+(&url.URL{Path: file}).EscapedPath()+"?ref="+url.QueryEscape(ref),
		nil,
	)
	if err != nil {
		return "", false, sdk.NewError(sdk.ErrInvalidResponse, "invalid changelog request", nil)
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	resp, err := c.BareDo(req)
	if err != nil {
		if failure := ghFailure(resp, err); failure != nil {
			return "", false, failure
		}
		return "", false, nil
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChangelog+1))
	if err != nil {
		return "", false, sdk.NewError(sdk.ErrHTTP, "reading changelog", nil)
	}
	if len(data) > maxChangelog {
		return string(data[:maxChangelog]), true, nil
	}
	return string(data), false, nil
}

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

var (
	validRepo   = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$`)
	heading     = regexp.MustCompile(`(?m)^(#{1,6})[ \t]+([^\n]+)`)
	link        = regexp.MustCompile(`\]\([^)]*\)`)
	punctuation = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

func section(text, v string) (string, string) {
	headings := heading.FindAllStringSubmatchIndex(text, -1)
	for i, h := range headings {
		title := strings.TrimSpace(link.ReplaceAllString(text[h[4]:h[5]], "]"))
		fields := strings.Fields(title)
		if len(fields) == 0 || strings.TrimPrefix(strings.Trim(fields[0], "[]"), "v") != strings.TrimPrefix(v, "v") {
			continue
		}
		end := len(text)
		for _, next := range headings[i+1:] {
			if next[3]-next[2] <= h[3]-h[2] {
				end = next[0]
				break
			}
		}
		slug := punctuation.ReplaceAllString(strings.ToLower(title), "")
		return strings.TrimSpace(text[h[1]:end]), strings.ReplaceAll(slug, " ", "-")
	}
	return "", ""
}
