// Command doup_ecosystem_cargo maintains Cargo dependencies in the mounted checkout.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...".
var buildVersion = "0.0.0-dev"

// The subprocess tests use their own working directory.
var workspace = "/workspace"

type plugin struct {
	config
	host    sdk.EcosystemImports
	log     *slog.Logger
	invalid error
	http    *http.Client
}

func environment() map[string]string {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

func main() {
	cfg, invalid := settings(environment())
	err := sdk.ServeEcosystem(func(host sdk.EcosystemImports) sdk.EcosystemExports {
		return &plugin{
			config:  cfg,
			invalid: invalid,
			host:    host,
			log:     slog.New(sdk.EcosystemLogHandler(host, nil)),
			http: &http.Client{
				Timeout:       45 * time.Second,
				CheckRedirect: noCrossOriginWithToken,
				Transport: &limitedTransport{
					base:      http.DefaultTransport,
					slots:     make(chan struct{}, 4),
					userAgent: "doup-ecosystem-cargo/" + buildVersion + " (https://github.com/brad-jones/doup-openspec)",
				},
			},
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving Cargo plugin:", err)
		os.Exit(1)
	}
}

// find is the scanned dependency a request names.
func (p *plugin) find(ctx context.Context, dep sdk.Dependency) (*group, error) {
	s, err := p.scan(ctx)
	if err != nil {
		return nil, err
	}
	g := s.find(dep)
	if g == nil {
		return nil, sdk.NewError(sdk.ErrNotFound, "the workspace doesn't declare "+dep.Name, nil)
	}
	return g, nil
}

func (p *plugin) DiscoverDeps(ctx context.Context) ([]sdk.Dependency, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	s, err := p.scan(ctx)
	if err != nil {
		return nil, err
	}
	deps := make([]sdk.Dependency, 0, len(s.groups))
	for _, g := range s.groups {
		deps = append(deps, g.dependency())
	}
	p.log.InfoContext(ctx, "discovered Cargo dependencies", "count", len(deps))
	return deps, nil
}

func (p *plugin) LookupVersions(ctx context.Context, params sdk.LookupVersionsParams) (*sdk.Versions, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	g, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	return p.lookup(ctx, g)
}

func (p *plugin) FetchReleaseNotes(
	ctx context.Context,
	params sdk.EcosystemFetchReleaseNotesParams,
) ([]sdk.EcosystemReleaseNote, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	g, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	return p.notes(ctx, g, params.To)
}

func (p *plugin) ResolveSources(ctx context.Context, params sdk.ResolveSourcesParams) ([]sdk.ReleaseSource, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	g, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	return p.sources(ctx, g, params.Versions)
}

func (p *plugin) ApplyUpdates(ctx context.Context, params sdk.ApplyUpdatesParams) error {
	if p.invalid != nil {
		return p.invalid
	}
	return p.apply(ctx, params.Dependency, params.To)
}
