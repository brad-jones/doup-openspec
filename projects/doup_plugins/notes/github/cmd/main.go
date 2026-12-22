// Command doup_notes_github is doup's official GitHub notes plugin. It reads the release notes of some versions of a
// package from its GitHub repository's releases & changelogs, served over its standard input & output. See README.md.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	// A scratch image has no CA roots. With the proxy on, SSL_CERT_FILE names its CA, which wins over these.
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...".
var buildVersion = "0.0.0-dev"

func main() {
	cfg, problems := loadConfig(os.LookupEnv)
	err := sdk.ServeNotes(func(host sdk.NotesImports) sdk.NotesExports {
		logger := slog.New(sdk.NotesLogHandler(host, &slog.HandlerOptions{Level: slog.LevelDebug}))
		return newPlugin(cfg, problems, logger, http.DefaultTransport)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving failed:", err) // Diagnostics go to stderr, never stdout.
		os.Exit(1)
	}
}

// plugin implements the notes interface against GitHub.
type plugin struct {
	cfg  config
	fail failer
	gh   *github.Client
	log  *slog.Logger
	// invalid fails every call when the config can't be used, nil otherwise.
	invalid error
}

func newPlugin(cfg config, problems []string, logger *slog.Logger, next http.RoundTripper) *plugin {
	p := &plugin{cfg: cfg, fail: failer{token: cfg.token}, log: logger}
	if len(problems) == 0 {
		gh, err := newGitHub(cfg, buildVersion, logger, p.fail.mask, next)
		if err != nil {
			problems = append(problems, "the GitHub client can't be made: "+err.Error())
		}
		p.gh = gh
	}
	if len(problems) > 0 {
		p.invalid = p.fail.fail(sdk.ErrInvalidConfig, "the plugin's config is invalid", problems...)
	}
	return p
}

// FetchReleaseNotes returns the notes of the versions that have a GitHub release in the source's repository, & for the
// others the section of their changelog. A version with neither is left out.
func (p *plugin) FetchReleaseNotes(
	ctx context.Context,
	params sdk.NotesFetchReleaseNotesParams,
) ([]sdk.NotesReleaseNote, error) {
	if p.invalid != nil {
		return nil, p.invalid
	}
	src, err := parseSource(params.Source, p.cfg.serverURL)
	if err != nil {
		return nil, err
	}
	wanted, given, err := parseVersions(params.Versions)
	if err != nil {
		return nil, err
	}
	p.log.DebugContext(
		ctx,
		"fetching release notes",
		"repository",
		src.owner+"/"+src.name,
		"versions",
		strings.Join(params.Versions, ","),
	)

	found, err := p.releaseNotes(ctx, src, wanted)
	if err != nil {
		return nil, err
	}
	if len(found) < len(wanted) {
		var missing []string
		for _, v := range wanted {
			if _, ok := found[v]; !ok {
				missing = append(missing, v)
			}
		}
		fromChangelog, err := p.changelogNotes(ctx, src, missing)
		if err != nil {
			return nil, err
		}
		for v, n := range fromChangelog {
			found[v] = n
		}
	}

	notes := []sdk.NotesReleaseNote{}
	for _, v := range wanted {
		if n, ok := found[v]; ok {
			notes = append(notes, sdk.NotesReleaseNote{Version: given[v], URL: n.url, Body: n.body})
		}
	}
	return notes, nil
}
