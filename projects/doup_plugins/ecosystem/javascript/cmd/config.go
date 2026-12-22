package main

import (
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/distribution/reference"
)

const (
	defaultNodeImage = "docker.io/library/node:24"
	defaultBunImage  = "docker.io/oven/bun"
	defaultBunTag    = "1"
)

type config struct {
	nodeImage, bunImage string
}

// settings reads the plugin's settings from its env. An image reference that doesn't parse fails with InvalidConfig,
// naming the env vars, never their values.
func settings(lookup func(string) (string, bool)) (config, error) {
	var c config
	var bad []string
	for _, s := range []struct {
		key string
		out *string
	}{{"NODE_IMAGE", &c.nodeImage}, {"BUN_IMAGE", &c.bunImage}} {
		value, ok := lookup(s.key)
		if !ok {
			continue
		}
		if _, err := reference.ParseNormalizedNamed(value); err != nil {
			bad = append(bad, s.key)
			continue
		}
		*s.out = value
	}
	if len(bad) > 0 {
		return config{}, sdk.NewError(sdk.ErrInvalidConfig, "invalid settings: "+strings.Join(bad, ", "), nil)
	}
	return c, nil
}
