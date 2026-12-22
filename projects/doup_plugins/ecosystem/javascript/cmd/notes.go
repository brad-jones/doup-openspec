package main

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func versionURL(registry, name, version string) string {
	if registry == defaultRegistry {
		return "https://www.npmjs.com/package/" + name + "/v/" + version
	}
	return packumentURL(registry, name) + "/" + url.PathEscape(version)
}

// notes lists the published versions after the current one up to `to`, without bodies: the host asks resolveSources
// where their notes are.
func (p *plugin) notes(ctx context.Context, dep sdk.Dependency, to string) ([]sdk.EcosystemReleaseNote, error) {
	current, err := currentOf(dep)
	if err != nil {
		return nil, err
	}
	target, err := semver.StrictNewVersion(to)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, to+" isn't a version", err)
	}
	registry, auth, err := p.registryOf(dep)
	if err != nil {
		return nil, err
	}
	pack, err := p.fetchPackument(ctx, registry, auth, dep.Name, false)
	if err != nil {
		return nil, err
	}
	out := []sdk.EcosystemReleaseNote{}
	seen := false
	for _, v := range eligibleVersions(pack, prereleaseInUse(dep, current) || target.Prerelease() != "") {
		if !v.GreaterThan(current) || v.GreaterThan(target) {
			continue
		}
		seen = seen || v.Equal(target)
		out = append(
			out,
			sdk.EcosystemReleaseNote{Version: v.Original(), URL: versionURL(registry, dep.Name, v.Original())},
		)
	}
	if _, ok := pack.Versions[to]; ok && !seen && target.GreaterThan(current) {
		out = append(out, sdk.EcosystemReleaseNote{Version: to, URL: versionURL(registry, dep.Name, to)})
	}
	return out, nil
}

var shorthand = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type repository struct {
	URL       string `json:"url"`
	Directory string `json:"directory"`
}

// parseRepository reads a packument's `repository`, a string or an object, reporting false for anything that isn't
// on GitHub.
func parseRepository(raw json.RawMessage) (repository, bool) {
	var r repository
	if err := json.Unmarshal(raw, &r); err != nil {
		if json.Unmarshal(raw, &r.URL) != nil {
			return r, false
		}
	}
	u := strings.TrimSpace(r.URL)
	switch {
	case strings.HasPrefix(u, "github:"), shorthand.MatchString(u):
	case strings.Contains(u, "github.com"):
	default:
		return r, false
	}
	r.URL = u
	return r, true
}

func tagPrefixes(name string) []string {
	out := []string{name}
	if short, ok := strings.CutPrefix(name, "@"); ok {
		if _, rest, found := strings.Cut(short, "/"); found {
			out = append(out, rest)
		}
	}
	return append(out, "")
}

func (p *plugin) resolve(ctx context.Context, dep sdk.Dependency, versions []string) ([]sdk.ReleaseSource, error) {
	registry, auth, err := p.registryOf(dep)
	if err != nil {
		return nil, err
	}
	pack, err := p.fetchPackument(ctx, registry, auth, dep.Name, true)
	if err != nil {
		return nil, err
	}
	var newest *semver.Version
	for _, v := range versions {
		if sv, err := semver.StrictNewVersion(v); err == nil && (newest == nil || sv.GreaterThan(newest)) {
			newest = sv
		}
	}
	raw := pack.Repository
	if newest != nil {
		if v, ok := pack.Versions[newest.Original()]; ok && len(v.Repository) > 0 {
			raw = v.Repository
		}
	}
	repo, ok := parseRepository(raw)
	if !ok {
		return nil, nil
	}
	source := map[string]any{"repository": repo.URL, "tagPrefixes": tagPrefixes(dep.Name)}
	if repo.Directory != "" {
		source["directory"] = repo.Directory
	}
	return []sdk.ReleaseSource{{Notes: "github", Source: source, Versions: versions}}, nil
}
