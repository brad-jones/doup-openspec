package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

type limitedTransport struct {
	base      http.RoundTripper
	slots     chan struct{}
	userAgent string
}

type releasingBody struct {
	io.ReadCloser
	release func()
}

func (b *releasingBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

func (l *limitedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case l.slots <- struct{}{}:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", l.userAgent)
	resp, err := l.base.RoundTrip(r)
	if err != nil {
		<-l.slots
		return nil, err
	}
	resp.Body = &releasingBody{resp.Body, func() { <-l.slots }}
	return resp, nil
}

// noCrossOriginWithToken fails a redirect to another origin of a request that carries a token.
func noCrossOriginWithToken(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return http.ErrUseLastResponse
	}
	first := via[0]
	if first.Header.Get("Authorization") != "" && (req.URL.Scheme != first.URL.Scheme || req.URL.Host != first.URL.Host) {
		return http.ErrUseLastResponse
	}
	return nil
}

// fetch reads a URL, status 404 being reported to the caller & every other failure being an `Http` error.
func (p *plugin) fetch(ctx context.Context, addr, token string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, 0, sdk.NewError(sdk.ErrInvalidInput, "invalid request", p.redact(err))
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, 0, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path, p.redact(err))
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, http.StatusNotFound, nil
	case resp.StatusCode != http.StatusOK:
		return nil, resp.StatusCode, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path+": "+resp.Status, nil)
	}
	const limit = 64 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, 0, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path, p.redact(err))
	}
	if len(data) > limit {
		return nil, 0, sdk.NewError(sdk.ErrInvalidResponse, "oversized "+req.URL.Path, nil)
	}
	return data, http.StatusOK, nil
}

type indexEntry struct {
	Vers   string `json:"vers"`
	Yanked bool   `json:"yanked"`
}

// release is a published version.
type release struct {
	v      version
	yanked bool
}

// indexOf is the sparse index a dependency is looked up in & the token that authenticates it.
func (p *plugin) indexOf(g *group) (string, string, error) {
	configs, err := p.cargoConfigs(g.occs[0].root)
	if err != nil {
		return "", "", err
	}
	index := ""
	if g.registry != nil {
		index = *g.registry
	} else {
		var ok bool
		if index, ok = p.defaultIndex(configs); !ok {
			return "", "", sdk.NewError(
				sdk.ErrInvalidWorkspace,
				"crates.io is replaced by a source that isn't a sparse registry",
				nil,
			)
		}
	}
	return index, p.tokenFor(configs, index), nil
}

// releases are the versions the registry publishes for the dependency, yanked ones included.
func (p *plugin) releases(ctx context.Context, g *group) ([]release, string, error) {
	index, token, err := p.indexOf(g)
	if err != nil {
		return nil, "", err
	}
	addr := index + indexPath(g.name)
	data, status, err := p.fetch(ctx, addr, token)
	if err != nil {
		return nil, "", err
	}
	if status == http.StatusNotFound {
		return nil, "", sdk.NewError(sdk.ErrNotFound, "crate "+g.name+" is not in the registry", nil)
	}
	var releases []release
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var entry indexEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, "", sdk.NewError(sdk.ErrInvalidResponse, "invalid index entry of "+g.name, err)
		}
		if v, err := parseVersion(entry.Vers); err == nil {
			releases = append(releases, release{v: v, yanked: entry.Yanked})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, "", sdk.NewError(sdk.ErrInvalidResponse, "invalid index of "+g.name, err)
	}
	return releases, addr, nil
}

// requirements are the parsed requirement of each occurrence.
func (g *group) requirements() ([]requirement, error) {
	var reqs []requirement
	for _, o := range g.occs {
		req, err := parseRequirement(o.requires)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "invalid requirement of "+g.name+" in "+o.manifest, err)
		}
		reqs = append(reqs, req)
	}
	return reqs, nil
}

// allowsPre is whether prereleases are eligible: only when the dependency already uses one.
func allowsPre(current version, reqs []requirement) bool {
	return current.isPre() || slices.ContainsFunc(reqs, requirement.hasPre)
}

func eligible(releases []release, allowPre bool) []version {
	var versions []version
	for _, r := range releases {
		if !r.yanked && (allowPre || !r.v.isPre()) {
			versions = append(versions, r.v)
		}
	}
	slices.SortFunc(versions, compareVersions)
	return versions
}

// selectVersions chooses next & latest from the eligible versions, nil when nothing is newer than the current version.
// Neither is lower than floor, the highest version any occurrence is locked at, or that occurrence's lock would not
// hold it.
func selectVersions(current, floor version, reqs []requirement, versions []version) *sdk.Versions {
	var next, latest *version
	for i := len(versions) - 1; i >= 0; i-- {
		v := versions[i]
		if latest == nil {
			latest = &versions[i]
		}
		if next == nil && compareVersions(v, floor) >= 0 &&
			slices.IndexFunc(reqs, func(r requirement) bool { return !r.matches(v) }) < 0 {
			next = &versions[i]
		}
	}
	if latest == nil || compareVersions(*latest, current) <= 0 || compareVersions(*latest, floor) < 0 {
		return nil
	}
	out := &sdk.Versions{Next: current.String()}
	if next != nil && compareVersions(*next, current) > 0 {
		out.Next = next.String()
	}
	if latest != nil && out.Next != latest.String() {
		l := latest.String()
		out.Latest = &l
	}
	return out
}

func (p *plugin) lookup(ctx context.Context, g *group) (*sdk.Versions, error) {
	reqs, err := g.requirements()
	if err != nil {
		return nil, err
	}
	dep := g.dependency()
	current, err := parseVersion(dep.CurrentVersion)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "invalid current version of "+g.name, err)
	}
	releases, _, err := p.releases(ctx, g)
	if err != nil {
		return nil, err
	}
	floor := current
	for _, o := range g.occs {
		if v, err := parseVersion(o.locked); err == nil && compareVersions(v, floor) > 0 {
			floor = v
		}
	}
	return selectVersions(current, floor, reqs, eligible(releases, allowsPre(current, reqs))), nil
}
