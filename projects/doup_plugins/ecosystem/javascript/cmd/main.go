// Command doup_ecosystem_javascript maintains the JavaScript dependencies of Bun, npm, pnpm & Yarn projects in the
// mounted checkout.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...".
var buildVersion = "0.0.0-dev"

// The e2e tests link their own working directory.
var workspace = "/workspace"

type plugin struct {
	cfg     config
	invalid error
	host    sdk.EcosystemImports
	log     *slog.Logger
	http    *http.Client
	root    string
	env     func(string) (string, bool)

	mu         sync.Mutex
	idx        *index
	packuments map[string]*packument
}

func main() {
	cfg, invalid := settings(os.LookupEnv)
	err := sdk.ServeEcosystem(func(host sdk.EcosystemImports) sdk.EcosystemExports {
		return &plugin{
			cfg:        cfg,
			invalid:    invalid,
			host:       host,
			log:        slog.New(sdk.EcosystemLogHandler(host, nil)),
			http:       newHTTPClient(),
			root:       workspace,
			env:        os.LookupEnv,
			packuments: map[string]*packument{},
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving JavaScript plugin:", err)
		os.Exit(1)
	}
}

// newHTTPClient never forwards credentials on a redirect, which may leave the path, or the host, they are for.
func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			req.Header.Del("Authorization")
			return nil
		},
	}
}

// index scans the workspace, reusing the last scan unless fresh is set.
func (p *plugin) index(fresh bool) (*index, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idx != nil && !fresh {
		return p.idx, nil
	}
	ix, err := scan(p.root, p.env)
	if err != nil {
		return nil, err
	}
	p.idx = ix
	return ix, nil
}

func (ix *index) projectOf(file string) *project {
	for _, p := range ix.projects {
		for _, f := range append(append([]string{}, p.manifests...), p.yamls...) {
			if f == file {
				return p
			}
		}
	}
	return nil
}

func (p *plugin) DiscoverDeps(ctx context.Context) ([]sdk.Dependency, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	ix, err := p.index(true)
	if err != nil {
		return nil, err
	}
	deps, err := ix.dependencies()
	if err != nil {
		return nil, err
	}
	p.log.InfoContext(ctx, "discovered JavaScript dependencies", "count", len(deps))
	if deps == nil {
		deps = []sdk.Dependency{}
	}
	return deps, nil
}

func (p *plugin) LookupVersions(ctx context.Context, params sdk.LookupVersionsParams) (*sdk.Versions, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	return p.lookup(ctx, params.Dependency)
}

func (p *plugin) FetchReleaseNotes(
	ctx context.Context,
	params sdk.EcosystemFetchReleaseNotesParams,
) ([]sdk.EcosystemReleaseNote, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	return p.notes(ctx, params.Dependency, params.To)
}

func (p *plugin) ResolveSources(ctx context.Context, params sdk.ResolveSourcesParams) ([]sdk.ReleaseSource, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	out, err := p.resolve(ctx, params.Dependency, params.Versions)
	if out == nil && err == nil {
		out = []sdk.ReleaseSource{}
	}
	return out, err
}

func (p *plugin) ApplyUpdates(ctx context.Context, params sdk.ApplyUpdatesParams) error {
	if p.invalid != nil {
		return p.invalid
	}
	return p.apply(ctx, params.Dependency, params.To)
}
