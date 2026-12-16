package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io"
	"net/http"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type limitedTransport struct {
	base      http.RoundTripper
	slots     chan struct{}
	userAgent string
}

type responseBody struct {
	io.ReadCloser
	release func()
}

func (b *responseBody) Close() error {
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
	r.Header.Set("Cache-Control", "no-cache")
	if l.userAgent != "" {
		r.Header.Set("User-Agent", l.userAgent)
	}
	resp, err := l.base.RoundTrip(r)
	if err != nil {
		<-l.slots
		return nil, err
	}
	resp.Body = &responseBody{resp.Body, func() { <-l.slots }}
	return resp, nil
}

func (p *plugin) get(ctx context.Context, addr string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid source request", p.redact(err))
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path, p.redact(err))
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone:
		return nil, sdk.NewError(sdk.ErrNotFound, "missing "+req.URL.Path, nil)
	case http.StatusOK:
	default:
		return nil, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path+": "+resp.Status, nil)
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, sdk.NewError(sdk.ErrHTTP, "reading "+req.URL.Path, p.redact(err))
	}
	if len(data) > limit {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "oversized "+req.URL.Path, nil)
	}
	return data, nil
}

func (p *plugin) releases(ctx context.Context) ([]string, error) {
	data, err := p.get(ctx, goSite+"/dl/?mode=json&include=all")
	if err != nil {
		return nil, err
	}
	var releases []struct {
		Version string
		Stable  bool
	}
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "decoding Go releases", err)
	}
	var versions []string
	for _, entry := range releases {
		if !entry.Stable {
			continue
		}
		if !version.IsValid(entry.Version) {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid Go release", nil)
		}
		versions = append(versions, strings.TrimPrefix(entry.Version, "go"))
	}
	if len(versions) == 0 {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "no stable Go releases", nil)
	}
	slices.SortFunc(versions, func(a, b string) int { return compare("go", a, b) })
	return slices.Compact(versions), nil
}

func (p *plugin) metadata(ctx context.Context, name, v, ext string) ([]byte, error) {
	escaped, err := module.EscapePath(name)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid module path", err)
	}
	suffix := ext
	if v != "" {
		tag, err := module.EscapeVersion(v)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid module version", err)
		}
		suffix = "@v/" + tag + ext
	}
	return p.get(ctx, p.proxy+"/"+escaped+"/"+suffix)
}

func (p *plugin) tags(ctx context.Context, name string) ([]string, error) {
	data, err := p.metadata(ctx, name, "", "@v/list")
	if err != nil {
		return nil, err
	}
	var tags []string
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		v := fields[0]
		if module.CanonicalVersion(v) != v || module.Check(name, v) != nil {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid release for "+name, nil)
		}
		if !module.IsPseudoVersion(v) {
			tags = append(tags, v)
		}
	}
	if len(tags) == 0 {
		data, err = p.metadata(ctx, name, "", "@latest")
		if err != nil {
			return nil, err
		}
		var info struct{ Version string }
		if err := json.Unmarshal(
			data,
			&info,
		); err != nil || module.Check(name, info.Version) != nil ||
			module.CanonicalVersion(info.Version) != info.Version {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid latest for "+name, err)
		}
		tags = append(tags, info.Version)
	}
	semver.Sort(tags)
	return slices.Compact(tags), nil
}

func (p *plugin) manifestAt(ctx context.Context, name, v string) (*modfile.File, error) {
	data, err := p.metadata(ctx, name, v, ".mod")
	if err != nil {
		if errors.Is(err, sdk.ErrNotFound) {
			return nil, sdk.NewError(sdk.ErrInvalidResponse, fmt.Sprintf("missing metadata for %s@%s", name, v), err)
		}
		return nil, err
	}
	m, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil || m.Module == nil {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "invalid metadata for "+name, err)
	}
	return m, nil
}
