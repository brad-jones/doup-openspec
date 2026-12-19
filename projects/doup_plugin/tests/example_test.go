package tests

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// The minimal ecosystem plugin of the README. It is compiled, but not run, as it serves on stdin & stdout.
func Example_ecosystemPlugin() {
	if err := doupplugin.ServeEcosystem(func(host doupplugin.EcosystemImports) doupplugin.EcosystemExports {
		return &npm{
			host:     host,
			logger:   slog.New(doupplugin.EcosystemLogHandler(host, nil)),
			registry: os.Getenv("REGISTRY"), // with: { registry: ... } in the repo config
		}
	}); err != nil {
		slog.Error("serving failed", "err", err) // Diagnostics go to stderr, never stdout.
		os.Exit(1)
	}
}

type npm struct {
	host     doupplugin.EcosystemImports
	logger   *slog.Logger
	registry string
}

func (p *npm) DiscoverDeps(ctx context.Context) ([]doupplugin.Dependency, error) {
	manifest := filepath.Join("/workspace", "package.json")
	if _, err := os.ReadFile(manifest); err != nil {
		return nil, doupplugin.NewError(doupplugin.ErrIo, "failed to read package.json", err)
	}
	p.logger.InfoContext(ctx, "found a manifest", "manifest", "package.json") // Carries the call's trace context.
	return []doupplugin.Dependency{}, nil                                     // Never nil: a null isn't an array.
}

func (p *npm) LookupVersions(context.Context, doupplugin.LookupVersionsParams) (*doupplugin.Versions, error) {
	return nil, nil // Up to date.
}

func (p *npm) FetchReleaseNotes(context.Context, doupplugin.EcosystemFetchReleaseNotesParams,
) ([]doupplugin.EcosystemReleaseNote, error) {
	return []doupplugin.EcosystemReleaseNote{}, nil
}

func (p *npm) ResolveSources(context.Context, doupplugin.ResolveSourcesParams) ([]doupplugin.ReleaseSource, error) {
	return nil, doupplugin.NewError(doupplugin.ErrUnsupported, "npm has no notes plugins", nil) // Optional.
}

func (p *npm) ApplyUpdates(ctx context.Context, params doupplugin.ApplyUpdatesParams) error {
	_, err := p.host.HostRun(ctx, doupplugin.HostRunParams{Request: doupplugin.RunRequest{
		Image:   "docker.io/library/node:22-slim",
		Command: []string{"npm", "install", params.Dependency.Name + "@" + params.To},
	}})
	if err != nil {
		return doupplugin.NewError(doupplugin.ErrContainer, "npm install failed", err)
	}
	return nil
}
