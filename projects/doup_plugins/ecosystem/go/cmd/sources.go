package main

import (
	"context"
	"encoding/json"
	"path"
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

// ownerPath finds the module path, from the one that starts the major version chain at name, which the version
// belongs to. It is the starting path itself, which also takes v0, v1 & +incompatible versions, or the path of the
// version's own major.
func ownerPath(name, v string) (string, bool) {
	if module.CanonicalVersion(v) != v {
		return "", false
	}
	if module.Check(name, v) == nil {
		return name, true
	}
	major, err := strconv.ParseUint(strings.TrimPrefix(semver.Major(v), "v"), 10, 32)
	if err != nil || major == 0 {
		return "", false
	}
	base, suffix, ok := module.SplitPathVersion(name)
	if !ok {
		return "", false
	}
	// A path further along the chain keeps its suffix style (`/v2`, `.v2` or `.v2-unstable`), & the chain only goes up.
	style, tail, current := "/v", "", uint64(1)
	if suffix != "" {
		style = suffix[:2]
		digits := strings.TrimSuffix(suffix[2:], "-unstable")
		tail = strings.TrimPrefix(suffix[2:], digits)
		if current, err = strconv.ParseUint(digits, 10, 32); err != nil {
			return "", false
		}
	}
	next := base + style + strconv.FormatUint(major, 10) + tail
	if major <= current || module.Check(next, v) != nil {
		return "", false
	}
	return next, true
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
	if r.dir = path.Clean(r.dir); r.dir == "." {
		r.dir = ""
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
