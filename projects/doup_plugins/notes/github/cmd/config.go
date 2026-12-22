package main

import (
	"net/url"
	"strings"
)

const (
	defaultAPIURL    = "https://api.github.com"
	defaultServerURL = "https://github.com"
)

// config is the plugin's config, read from the env vars its container starts with, see README.md.
type config struct {
	// apiURL is github_api_url, without a trailing `/`.
	apiURL string
	// serverURL is github_server_url, or what is derived from apiURL, without a trailing `/`.
	serverURL string
	// token is github_token: the real token, or the proxy's placeholder for it.
	token string
}

// loadConfig reads the plugin's config with lookup, eg: os.LookupEnv. It returns every invalid setting by its env var,
// none of which ever holds a value.
func loadConfig(lookup func(string) (string, bool)) (config, []string) {
	var cfg config
	var problems []string

	cfg.apiURL = defaultAPIURL
	if raw, ok := lookup("GITHUB_API_URL"); ok {
		if base, ok := baseURL(raw); ok {
			cfg.apiURL = base
		} else {
			problems = append(
				problems,
				"GITHUB_API_URL must be an absolute http or https URL without credentials, query or fragment",
			)
		}
	}

	if raw, ok := lookup("GITHUB_SERVER_URL"); ok {
		if base, ok := baseURL(raw); ok {
			cfg.serverURL = base
		} else {
			problems = append(
				problems,
				"GITHUB_SERVER_URL must be an absolute http or https URL without credentials, query or fragment",
			)
		}
	} else if len(problems) == 0 {
		cfg.serverURL = deriveServerURL(cfg.apiURL)
	}

	if token, ok := lookup("GITHUB_TOKEN"); ok {
		if token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
			problems = append(problems, "GITHUB_TOKEN must be printable ASCII without whitespace")
		}
		cfg.token = token
	}
	return cfg, problems
}

// baseURL is raw without its trailing `/`, when it is an absolute http or https URL with a host & without credentials,
// a
// query or a fragment.
func baseURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return "", false
	}
	return strings.TrimRight(raw, "/"), true
}

// deriveServerURL is GitHub's web address from its API's: the API's origin without a leading `api.` on its host, else
// the
// API's origin when its path ends with `/api/v3`, else github.com.
func deriveServerURL(apiURL string) string {
	u, err := url.Parse(apiURL)
	if err != nil {
		return defaultServerURL
	}
	origin := u.Scheme + "://" + u.Host
	if rest, ok := strings.CutPrefix(u.Host, "api."); ok {
		return u.Scheme + "://" + rest
	}
	if strings.HasSuffix(u.Path, "/api/v3") {
		return origin
	}
	return defaultServerURL
}
