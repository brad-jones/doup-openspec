package main

import (
	_ "crypto/sha256"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/distribution/reference"
)

const (
	defaultCargoImage = "docker.io/library/rust:1-slim"
	defaultCratesIdx  = "https://index.crates.io/"
	defaultCratesAPI  = "https://crates.io/api/v1"
)

// registrySetting is what the config says about one alternate registry, by its name as an env var spells it.
type registrySetting struct {
	index, token string
}

type config struct {
	image       string
	cratesIndex string // with a trailing slash
	cratesAPI   string // without
	registries  map[string]registrySetting
}

// registryKey spells a registry's name as Cargo's env vars do: `my-reg` is `MY_REG`.
func registryKey(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// normalizeIndex is the form a registry is identified by: no `sparse+`, & a trailing slash.
func normalizeIndex(raw string) string {
	raw = strings.TrimPrefix(raw, "sparse+")
	if !strings.HasSuffix(raw, "/") {
		raw += "/"
	}
	return raw
}

func settings(env map[string]string) (config, error) {
	var bad []string
	plain := func(key, fallback string) string {
		raw, ok := env[key]
		if !ok {
			return fallback
		}
		if !validURL(raw, "http", "https") {
			bad = append(bad, key)
			return fallback
		}
		return raw
	}
	c := config{
		cratesIndex: strings.TrimRight(plain("CRATES_IO_INDEX", defaultCratesIdx), "/") + "/",
		cratesAPI:   strings.TrimRight(plain("CRATES_IO_API", defaultCratesAPI), "/"),
		registries:  map[string]registrySetting{},
		image:       defaultCargoImage,
	}
	if image, ok := env["CARGO_IMAGE"]; ok {
		if _, err := reference.ParseNormalizedNamed(image); err != nil || strings.ContainsAny(image, " \t\n") {
			bad = append(bad, "CARGO_IMAGE")
		} else {
			c.image = image
		}
	}
	for key, value := range env {
		name, ok := strings.CutPrefix(key, "CARGO_REGISTRIES_")
		if !ok {
			continue
		}
		setting := func(suffix string) (string, bool) {
			n, ok := strings.CutSuffix(name, suffix)
			return n, ok && n != ""
		}
		if n, ok := setting("_INDEX"); ok {
			if !validURL(value, "sparse+http", "sparse+https") {
				bad = append(bad, key)
				continue
			}
			s := c.registries[n]
			s.index = value
			c.registries[n] = s
		} else if n, ok := setting("_TOKEN"); ok {
			if value == "" ||
				strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) >= 0 {
				bad = append(bad, key)
				continue
			}
			s := c.registries[n]
			s.token = value
			c.registries[n] = s
		}
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return config{}, sdk.NewError(sdk.ErrInvalidConfig, "invalid settings: "+strings.Join(bad, ", "), nil)
	}
	return c, nil
}

func validURL(raw string, schemes ...string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		strings.ContainsAny(raw, " \t\n#?") {
		return false
	}
	return slices.Contains(schemes, u.Scheme)
}

// tokens are every registry token of the config, to be kept out of messages.
func (c config) tokens() []string {
	var tokens []string
	for _, r := range c.registries {
		if r.token != "" {
			tokens = append(tokens, r.token)
		}
	}
	return tokens
}

func (c config) redact(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, token := range c.tokens() {
		msg = strings.ReplaceAll(msg, token, "[redacted]")
	}
	if msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

// toolEnv are the registry settings Cargo reads from its environment too, given to every run.
func (c config) toolEnv() map[string]string {
	env := map[string]string{}
	for name, r := range c.registries {
		if r.index != "" {
			env["CARGO_REGISTRIES_"+name+"_INDEX"] = r.index
		}
		if r.token != "" {
			env["CARGO_REGISTRIES_"+name+"_TOKEN"] = r.token
			// Cargo only reads a token variable through the cargo:token provider, which an index that requires
			// authentication doesn't get by default.
			env["CARGO_REGISTRIES_"+name+"_CREDENTIAL_PROVIDER"] = "cargo:token"
		}
	}
	return env
}
