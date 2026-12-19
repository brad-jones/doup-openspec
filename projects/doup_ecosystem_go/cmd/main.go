// Command doup_ecosystem_go maintains Go modules in the mounted checkout.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...". It isn't `version`, which go/version is.
var buildVersion = "0.0.0-dev"

// The subprocess tests link a local release service and use their own working directory.
var (
	workspace = "/workspace"
	goSite    = "https://go.dev"
)

type plugin struct {
	config
	host    sdk.EcosystemImports
	log     *slog.Logger
	invalid error
	http    *http.Client
}

func main() {
	cfg, invalid := settings(os.LookupEnv)
	err := sdk.ServeEcosystem(func(host sdk.EcosystemImports) sdk.EcosystemExports {
		return &plugin{
			config:  cfg,
			invalid: invalid,
			host:    host,
			log:     slog.New(sdk.EcosystemLogHandler(host, nil)),
			http: &http.Client{
				Timeout: 45 * time.Second,
				Transport: &limitedTransport{
					base:      http.DefaultTransport,
					slots:     make(chan struct{}, 4),
					userAgent: "doup-ecosystem-go/" + buildVersion,
				},
			},
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving Go plugin:", err)
		os.Exit(1)
	}
}

func (p *plugin) DiscoverDeps(ctx context.Context) ([]sdk.Dependency, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	idx, err := p.scan(ctx)
	if err != nil {
		return nil, err
	}
	deps := idx.dependencies()
	p.log.InfoContext(ctx, "discovered Go dependencies", "count", len(deps))
	return deps, nil
}

func (p *plugin) LookupVersions(ctx context.Context, params sdk.LookupVersionsParams) (*sdk.Versions, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	group, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	return p.lookup(ctx, group, "")
}

func (p *plugin) FetchReleaseNotes(
	ctx context.Context,
	params sdk.EcosystemFetchReleaseNotesParams,
) ([]sdk.EcosystemReleaseNote, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	group, err := p.find(ctx, params.Dependency)
	if err != nil {
		return nil, err
	}
	return p.notes(ctx, group, params.To)
}

// ResolveSources is unsupported: the plugin has no notes plugins yet, so a version without notes stays without.
func (p *plugin) ResolveSources(context.Context, sdk.ResolveSourcesParams) ([]sdk.ReleaseSource, error) {
	return nil, sdk.NewError(sdk.ErrUnsupported, "resolveSources is not implemented", nil)
}

func (p *plugin) ApplyUpdates(ctx context.Context, params sdk.ApplyUpdatesParams) error {
	if p.invalid != nil {
		return p.invalid
	}
	group, err := p.find(ctx, params.Dependency)
	if err != nil {
		return err
	}
	return p.apply(ctx, group, params.To)
}
