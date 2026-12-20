package main

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// notesPlugin is the name the image's dev.doup.notes.<name> label declares the GitHub notes plugin by.
const notesPlugin = "github"

func (p *plugin) ResolveSources(
	ctx context.Context,
	params sdk.ResolveSourcesParams,
) ([]sdk.ReleaseSource, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	group, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	out := []sdk.ReleaseSource{}
	if language(group.Name) {
		return out, nil
	}
	index := map[string]int{}
	for _, v := range params.Versions {
		name, ok := ownerPath(group.Name, v)
		if !ok {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid module release", nil)
		}
		src, err := p.releaseSource(ctx, name, v)
		if err != nil {
			return nil, err
		}
		if src == nil {
			continue
		}
		key, err := json.Marshal(src)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid release source", err)
		}
		i, ok := index[string(key)]
		if !ok {
			i = len(out)
			index[string(key)] = i
			out = append(out, sdk.ReleaseSource{Notes: notesPlugin, Source: src, Versions: []string{}})
		}
		if !slices.Contains(out[i].Versions, v) {
			out[i].Versions = append(out[i].Versions, v)
		}
	}
	return out, nil
}

// ownerPath finds the module path in the major version chain that starts at name which the version belongs to.
func ownerPath(name, v string) (string, bool) {
	if module.CanonicalVersion(v) != v {
		return "", false
	}
	// Each successor is one major higher, so a version can't belong to a path further along than its own major.
	major, err := strconv.Atoi(strings.TrimPrefix(semver.Major(v), "v"))
	if err != nil {
		return "", false
	}
	for i := 0; name != "" && i <= major; i, name = i+1, successor(name) {
		if module.Check(name, v) == nil {
			return name, true
		}
	}
	return "", false
}

// releaseSource is the notes-github source of one version, or nil when the module isn't on GitHub.
func (p *plugin) releaseSource(ctx context.Context, name, v string) (map[string]any, error) {
	r, err := p.repository(ctx, name, v)
	if err != nil || r.owner == "" {
		return nil, err
	}
	if !validRepo.MatchString(r.owner) || !validRepo.MatchString(r.name) || strings.Contains(r.dir, "..") ||
		strings.HasPrefix(r.dir, "/") {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid GitHub origin", nil)
	}
	src := map[string]any{"repository": r.owner + "/" + r.name, "tagPrefixes": []string{r.dir}}
	if r.dir != "" {
		src["directory"] = r.dir
	}
	if module.IsPseudoVersion(v) {
		rev, err := module.PseudoVersionRev(v)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid pseudo-version", err)
		}
		src["ref"] = rev
	}
	return src, nil
}
