package main

import (
	"context"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
)

const (
	// maxReleasePages is the most pages of releases that are read, at releasesPerPage each.
	maxReleasePages  = 10
	releasesPerPage  = 100
	releaseFailedMsg = "failed to list the releases"
)

// note is the notes of one version, before they are returned.
type note struct{ url, body string }

// releaseNotes returns the notes of the GitHub releases of src that belong to the wanted, normalized, versions. It
// reads
// releases newest first until every wanted version has one, there are no more, or maxReleasePages have been read.
func (p *plugin) releaseNotes(ctx context.Context, src source, wanted []string) (map[string]note, error) {
	found := map[string]note{}
	ranks := map[string]int{}
	want := map[string]bool{}
	for _, v := range wanted {
		want[v] = true
	}
	opt := &github.ListOptions{PerPage: releasesPerPage, Page: 1}
	for range maxReleasePages {
		releases, resp, err := p.gh.Repositories.ListReleases(ctx, src.owner, src.name, opt)
		if err != nil {
			if notFound(err) {
				return found, nil
			}
			return nil, p.fail.githubError(releaseFailedMsg, err)
		}
		for _, rel := range releases {
			if rel == nil || rel.GetDraft() || strings.TrimSpace(rel.GetBody()) == "" {
				continue
			}
			v, rank, ok := matchTag(rel.GetTagName(), src.prefixes)
			if !ok || !want[v] {
				continue
			}
			if _, seen := found[v]; seen && ranks[v] <= rank {
				continue
			}
			if rel.GetHTMLURL() == "" {
				return nil, p.fail.fail(sdk.ErrInvalidResponse, releaseFailedMsg, "a release has no page URL")
			}
			found[v], ranks[v] = note{url: rel.GetHTMLURL(), body: truncate(rel.GetBody(), rel.GetHTMLURL(), false)}, rank
		}
		if len(found) == len(want) || resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}
	return found, nil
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
