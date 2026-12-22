package main

import (
	_ "crypto/sha256"
	"net/url"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/distribution/reference"
)

const publicProxy = "https://proxy.golang.org"

type config struct {
	proxy, image string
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
	c := config{proxy: base("GOPROXY", publicProxy)}
	if image, ok := lookup("GO_IMAGE"); ok {
		if _, err := reference.ParseNormalizedNamed(image); err != nil {
			bad = append(bad, "GO_IMAGE")
		}
		c.image = image
	}
	if len(bad) > 0 {
		return config{}, sdk.NewError(sdk.ErrInvalidConfig, "invalid settings: "+strings.Join(bad, ", "), nil)
	}
	return c, nil
}
