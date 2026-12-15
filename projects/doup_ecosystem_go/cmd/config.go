package main

import (
	_ "crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"unicode"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/distribution/reference"
)

const publicProxy = "https://proxy.golang.org"

type config struct {
	proxy, image, api, token string
}

func settings(lookup func(string) (string, bool)) (config, error) {
	var bad []string
	base := func(key, fallback string) string {
		raw, ok := lookup(key)
		if !ok {
			return fallback
		}
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") ||
			u.User != nil || strings.ContainsAny(raw, "?#,| \n\t") {
			bad = append(bad, key)
			return ""
		}
		return strings.TrimRight(u.String(), "/")
	}
	c := config{proxy: base("GOPROXY", publicProxy), api: base("GITHUB_API_URL", "https://api.github.com")}
	if image, ok := lookup("GO_IMAGE"); ok {
		if _, err := reference.ParseNormalizedNamed(image); err != nil {
			bad = append(bad, "GO_IMAGE")
		}
		c.image = image
	}
	if token, ok := lookup("GITHUB_TOKEN"); ok {
		if token == "" ||
			strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) >= 0 {
			bad = append(bad, "GITHUB_TOKEN")
		}
		c.token = token
	}
	if len(bad) > 0 {
		return config{}, sdk.NewError(sdk.ErrInvalidConfig, "invalid settings: "+strings.Join(bad, ", "), nil)
	}
	return c, nil
}

func (c config) redact(err error) error {
	if err == nil || c.token == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), c.token, "[redacted]"))
}
