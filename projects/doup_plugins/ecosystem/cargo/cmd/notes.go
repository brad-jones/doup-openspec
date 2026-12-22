package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// notes are one entry per eligible version after the dependency's current version through `to`, without bodies: the
// registry publishes none, & resolveSources says where they can be found.
func (p *plugin) notes(ctx context.Context, g *group, to string) ([]sdk.EcosystemReleaseNote, error) {
	target, err := parseVersion(to)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid version "+to, err)
	}
	reqs, err := g.requirements()
	if err != nil {
		return nil, err
	}
	dep := g.dependency()
	current, err := parseVersion(dep.CurrentVersion)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "invalid current version of "+g.name, err)
	}
	releases, indexURL, err := p.releases(ctx, g)
	if err != nil {
		return nil, err
	}
	notes := []sdk.EcosystemReleaseNote{}
	for _, v := range eligible(releases, allowsPre(current, reqs) || target.isPre()) {
		if compareVersions(v, current) <= 0 || compareVersions(v, target) > 0 {
			continue
		}
		page := indexURL
		if g.registry == nil {
			page = "https://crates.io/crates/" + url.PathEscape(g.name) + "/" + v.String()
		}
		notes = append(notes, sdk.EcosystemReleaseNote{Version: v.String(), URL: page})
	}
	return notes, nil
}

// sources names notes-github for a crates.io crate whose repository is on github.com.
func (p *plugin) sources(ctx context.Context, g *group, versions []string) ([]sdk.ReleaseSource, error) {
	if g.registry != nil {
		return []sdk.ReleaseSource{}, nil
	}
	body, status, err := p.fetch(ctx, p.cratesAPI+"/crates/"+url.PathEscape(g.name), "")
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return []sdk.ReleaseSource{}, nil
	}
	var meta struct {
		Crate struct {
			Repository string `json:"repository"`
		} `json:"crate"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid crates.io metadata of "+g.name, err)
	}
	repo := strings.TrimSpace(meta.Crate.Repository)
	u, err := url.Parse(repo)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		(!strings.EqualFold(u.Host, "github.com") && !strings.EqualFold(u.Host, "www.github.com")) {
		return []sdk.ReleaseSource{}, nil
	}
	return []sdk.ReleaseSource{{
		Notes:    "github",
		Source:   map[string]any{"repository": repo, "tagPrefixes": []string{g.name, ""}},
		Versions: versions,
	}}, nil
}
