package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// defaultAPIURL is github.com's API, used when github_api_url isn't set.
const defaultAPIURL = "https://api.github.com/"

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	tokenPattern      = regexp.MustCompile(`^[!-~]+$`)
)

// config is the plugin's config, read from the env vars its container starts with, see README.md.
type config struct {
	// repository is github_repository, eg: `acme/app`, split into owner & name.
	repository, owner, name string
	// token is github_token: the real token, or the proxy's placeholder for it.
	token string
	// apiURL is github_api_url, always ending in `/`.
	apiURL string
}

// loadConfig reads the plugin's config with getenv, eg: os.Getenv. It returns every problem it found, one per setting,
// none of which ever holds the token's value.
func loadConfig(getenv func(string) string) (config, []string) {
	var cfg config
	var problems []string

	cfg.repository = getenv("GITHUB_REPOSITORY")
	switch {
	case cfg.repository == "":
		problems = append(problems, "github_repository is required, eg: acme/app")
	case !repositoryPattern.MatchString(cfg.repository):
		problems = append(problems, fmt.Sprintf(
			"github_repository %q must be an owner & a name joined by a /, eg: acme/app", cfg.repository))
	default:
		cfg.owner, cfg.name, _ = strings.Cut(cfg.repository, "/")
	}

	cfg.token = getenv("GITHUB_TOKEN")
	switch {
	case cfg.token == "":
		problems = append(problems, "github_token is required")
	case !tokenPattern.MatchString(cfg.token):
		problems = append(problems, "github_token must only hold printable ASCII characters without whitespace")
	}

	cfg.apiURL = defaultAPIURL
	if raw := getenv("GITHUB_API_URL"); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, fmt.Sprintf(
				"github_api_url %q must be an absolute http or https URL, eg: https://ghe.example.com/api/v3", raw))
		} else {
			cfg.apiURL = strings.TrimSuffix(raw, "/") + "/"
		}
	}
	return cfg, problems
}
