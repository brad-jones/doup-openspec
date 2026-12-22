package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

type packument struct {
	DistTags   map[string]string      `json:"dist-tags"`
	Versions   map[string]packVersion `json:"versions"`
	Repository json.RawMessage        `json:"repository"`
}

type packVersion struct {
	Deprecated json.RawMessage `json:"deprecated"`
	Repository json.RawMessage `json:"repository"`
}

func (v packVersion) deprecated() bool {
	var s string
	if json.Unmarshal(v.Deprecated, &s) == nil {
		return s != ""
	}
	var b bool
	return json.Unmarshal(v.Deprecated, &b) == nil && b
}

// cacheKey keeps the registry, the package & the form apart, so `team`+`afoo` isn't `teama`+`foo`.
func cacheKey(registry, name string, full bool) string {
	return fmt.Sprintf("%s\x00%s\x00%t", registry, name, full)
}

func packumentURL(registry, name string) string {
	return strings.TrimRight(registry, "/") + "/" + strings.ReplaceAll(name, "/", "%2F")
}

// fetchPackument reads a package's packument from its registry. The abbreviated form is enough for versions; the full
// one also has the repository.
func (p *plugin) fetchPackument(ctx context.Context, registry, auth, name string, full bool) (*packument, error) {
	key := cacheKey(registry, name, full)
	p.mu.Lock()
	cached := p.packuments[key]
	p.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	target := packumentURL(registry, name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid registry URL "+registry, err)
	}
	accept := "application/json"
	if !full {
		accept = "application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "doup-ecosystem-javascript/"+buildVersion)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrHTTP, "failed to request "+target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, sdk.NewError(sdk.ErrNotFound, name+" isn't in "+registry, nil)
	case resp.StatusCode/100 != 2:
		return nil, sdk.NewError(sdk.ErrHTTP, "failed to request "+target, fmt.Errorf("status %s", resp.Status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return nil, sdk.NewError(sdk.ErrHTTP, "failed to read "+target, err)
	}
	var out packument
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidResponse, "failed to parse the packument of "+name, err)
	}
	p.mu.Lock()
	p.packuments[key] = &out
	p.mu.Unlock()
	return &out, nil
}
