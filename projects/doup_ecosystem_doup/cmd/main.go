// Command doup_ecosystem_doup keeps the plugin pins of a repo's doup config & lock file up to date. See README.md.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
	// A scratch image has no CA roots. With the proxy on, SSL_CERT_FILE names its CA, which wins over these.
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...".
var buildVersion = "0.0.0-dev"

// workspace is where the checkout is mounted. The end to end tests build the plugin with their own.
var workspace = "/workspace"

// label is the OCI label that says where an image's source is.
const sourceLabel = "org.opencontainers.image.source"

type plugin struct {
	log      *slog.Logger
	registry *doupregistry.Client
}

func main() {
	err := sdk.ServeEcosystem(func(host sdk.EcosystemImports) sdk.EcosystemExports {
		log := slog.New(sdk.EcosystemLogHandler(host, nil))
		return &plugin{
			log:      log,
			registry: doupregistry.New(doupregistry.Options{Logger: log, UserAgent: "doup-ecosystem-doup/" + buildVersion}),
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving failed:", err) // Diagnostics go to stderr, never stdout.
		os.Exit(1)
	}
}

func (p *plugin) DiscoverDeps(ctx context.Context) ([]sdk.Dependency, error) {
	repo, err := readRepo(workspace)
	if err != nil {
		return nil, err
	}
	if repo == nil {
		return []sdk.Dependency{}, nil
	}
	deps := repo.dependencies()
	p.log.InfoContext(ctx, "discovered plugin dependencies", "count", len(deps))
	return deps, nil
}

func (p *plugin) LookupVersions(ctx context.Context, params sdk.LookupVersionsParams) (*sdk.Versions, error) {
	return p.lookup(ctx, params.Dependency)
}

func (p *plugin) FetchReleaseNotes(ctx context.Context, params sdk.EcosystemFetchReleaseNotesParams,
) ([]sdk.EcosystemReleaseNote, error) {
	return p.notes(ctx, params.Dependency, params.To)
}

func (p *plugin) ResolveSources(ctx context.Context, params sdk.ResolveSourcesParams) ([]sdk.ReleaseSource, error) {
	return p.sources(ctx, params.Dependency, params.Versions)
}

func (p *plugin) ApplyUpdates(ctx context.Context, params sdk.ApplyUpdatesParams) error {
	return p.apply(ctx, params.Dependency, params.To)
}
