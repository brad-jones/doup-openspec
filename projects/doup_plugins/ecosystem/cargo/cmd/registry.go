package main

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/pelletier/go-toml/v2"
)

type cargoConfigFile struct {
	Registries map[string]struct {
		Index string `toml:"index"`
	} `toml:"registries"`
	Source map[string]struct {
		ReplaceWith string `toml:"replace-with"`
		Registry    string `toml:"registry"`
	} `toml:"source"`
}

// indexPath is where a crate lives in a sparse index, eg: `se/rd/serde`.
func indexPath(name string) string {
	name = strings.ToLower(name)
	switch len(name) {
	case 1, 2:
		return string(rune('0'+len(name))) + "/" + name
	case 3:
		return "3/" + name[:1] + "/" + name
	}
	return name[:2] + "/" + name[2:4] + "/" + name
}

// sameCrate compares names as Cargo does: ignoring case, with `-` & `_` equal.
func sameCrate(a, b string) bool {
	return strings.EqualFold(strings.ReplaceAll(a, "_", "-"), strings.ReplaceAll(b, "_", "-"))
}

// cargoConfigs are the Cargo config files that apply to the manifest directory dir (relative to the workspace),
// closest first, up to the workspace's root.
func (p *plugin) cargoConfigs(dir string) ([]cargoConfigFile, error) {
	var files []cargoConfigFile
	for d := path.Clean(filepath.ToSlash(dir)); ; d = path.Dir(d) {
		// Cargo prefers the file without the extension when both exist.
		for _, name := range []string{"config", "config.toml"} {
			file := filepath.Join(workspace, filepath.FromSlash(d), ".cargo", name)
			data, err := os.ReadFile(file)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			rel := path.Join(d, ".cargo", name)
			if err != nil {
				return nil, sdk.NewError(sdk.ErrIo, "failed to read "+rel, err)
			}
			var cfg cargoConfigFile
			if err := toml.Unmarshal(data, &cfg); err != nil {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+rel, err)
			}
			files = append(files, cfg)
			break
		}
		if d == "." || d == "/" {
			return files, nil
		}
	}
}

// aliasIndex is the sparse index of a registry named alias for a manifest, ok false when it can't be used: a setting
// wins over the closest config that defines it.
func (p *plugin) aliasIndex(configs []cargoConfigFile, alias string) (string, bool) {
	raw := p.registries[registryKey(alias)].index
	for _, cfg := range configs {
		if raw != "" {
			break
		}
		raw = cfg.Registries[alias].Index
	}
	if !strings.HasPrefix(raw, "sparse+") {
		return "", false
	}
	return normalizeIndex(raw), true
}

// defaultIndex is where crates.io crates are looked up for a manifest: crates.io, or the registry its source is
// replaced
// with.
func (p *plugin) defaultIndex(configs []cargoConfigFile) (string, bool) {
	name := "crates-io"
	for range 10 {
		var next, registry string
		for _, cfg := range configs {
			if src, ok := cfg.Source[name]; ok && (src.ReplaceWith != "" || src.Registry != "") {
				next, registry = src.ReplaceWith, src.Registry
				break
			}
		}
		switch {
		case next != "":
			name = next
		case registry != "":
			if !strings.HasPrefix(registry, "sparse+") {
				return "", false
			}
			return normalizeIndex(registry), true
		case name == "crates-io":
			return p.cratesIndex, true
		default:
			return p.aliasIndex(configs, name)
		}
	}
	return "", false
}

// tokenFor is the token of the registry defined with index, if the config has one. Only that registry's token ever
// authenticates a request to it.
func (p *plugin) tokenFor(configs []cargoConfigFile, index string) string {
	for key, setting := range p.registries {
		if setting.token == "" {
			continue
		}
		defined := setting.index
		for _, cfg := range configs {
			if defined != "" {
				break
			}
			for alias, reg := range cfg.Registries {
				if registryKey(alias) == key {
					defined = reg.Index
				}
			}
		}
		if strings.HasPrefix(defined, "sparse+") && normalizeIndex(defined) == index {
			return setting.token
		}
	}
	return ""
}

// replacesCratesIo is whether any of the configs replaces the crates.io source.
func replacesCratesIo(configs []cargoConfigFile) bool {
	for _, cfg := range configs {
		if src, ok := cfg.Source["crates-io"]; ok && (src.ReplaceWith != "" || src.Registry != "") {
			return true
		}
	}
	return false
}
