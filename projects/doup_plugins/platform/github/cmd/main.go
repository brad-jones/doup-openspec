// Command doup_platform_github is doup's official GitHub platform plugin. It manages doup's pull requests & inspects
// its branches on GitHub, served over its standard input & output. See README.md.
package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	// A scratch image has no CA roots. With the proxy on, SSL_CERT_FILE names its CA, which wins over these.
	_ "golang.org/x/crypto/x509roots/fallback"
)

// buildVersion is set at build time, with -ldflags "-X main.buildVersion=...".
var buildVersion = "0.0.0-dev"

func main() {
	cfg, problems := loadConfig(os.Getenv)
	err := doupplugin.ServePlatform(func(host doupplugin.PlatformImports) doupplugin.PlatformExports {
		logger := slog.New(doupplugin.PlatformLogHandler(host, &slog.HandlerOptions{Level: slog.LevelDebug}))
		return newPlugin(cfg, problems, logger, http.DefaultTransport)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "serving failed:", err) // Diagnostics go to stderr, never stdout.
		os.Exit(1)
	}
}

// plugin implements the platform interface against GitHub.
type plugin struct {
	cfg     config
	failer  failer
	retrier retrier
	gh      *github.Client
	// invalid fails every call when the config can't be used, nil otherwise.
	invalid error
}

func newPlugin(cfg config, problems []string, logger *slog.Logger, next http.RoundTripper) *plugin {
	f := failer{token: cfg.token}
	p := &plugin{
		cfg:     cfg,
		failer:  f,
		retrier: retrier{logger: logger, sleep: sleep, mask: f.mask},
	}
	if len(problems) == 0 {
		gh, err := newGitHub(cfg, buildVersion, logger, next)
		if err != nil {
			problems = append(problems, err.Error())
		}
		p.gh = gh
	}
	if len(problems) > 0 {
		p.invalid = p.failer.fail(doupplugin.ErrInvalidConfig, "the plugin's config is invalid", problems...)
	}
	return p
}

// ready fails when the config can't be used, so a call sends nothing to GitHub.
func (p *plugin) ready() error { return p.invalid }
