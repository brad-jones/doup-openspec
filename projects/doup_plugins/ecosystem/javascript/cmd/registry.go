package main

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"
)

const defaultRegistry = "https://registry.npmjs.org"

// scopedCredential is a scope's credentials & the registry they are for.
type scopedCredential struct {
	credential
	registry string
}

type credential struct {
	token string // sent as a bearer token
	basic string // base64 of user:password
}

// registries is what a project's .npmrc, bunfig.toml & .yarnrc.yml say about where its packages are & how to reach it.
type registries struct {
	def    string
	scopes map[string]string
	creds  map[string]credential       // by `host/path/`
	scoped map[string]scopedCredential // by scope, for scopes that share a registry but not its credentials
	refs   map[string]string           // env vars the files refer to, with their values when set
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\??\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

func (r *registries) expand(s string, env func(string) (string, bool), dollar bool) string {
	return envRef.ReplaceAllStringFunc(s, func(m string) string {
		sub := envRef.FindStringSubmatch(m)
		name := sub[1]
		if name == "" {
			if !dollar {
				return m
			}
			name = sub[2]
		}
		v, _ := env(name)
		r.refs[name] = v
		return v
	})
}

func normalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + strings.TrimPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/")
	}
	u.Host = strings.ToLower(u.Host)
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return strings.TrimRight(u.String(), "/")
}

// credKey is the `host/path/` form credentials are keyed by, whatever the scheme.
func credKey(raw string) string {
	u, err := url.Parse(normalizeURL(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/") + "/"
}

// loadRegistries reads the registry files in dir. Later files (bunfig.toml, .yarnrc.yml) win over the .npmrc for the
// same scope, as the tools that read them do.
func loadRegistries(dir string, env func(string) (string, bool)) (*registries, error) {
	r := &registries{
		def:    defaultRegistry,
		scopes: map[string]string{},
		creds:  map[string]credential{},
		scoped: map[string]scopedCredential{},
		refs:   map[string]string{},
	}
	read := func(name string) ([]byte, error) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, sdk.NewError(sdk.ErrIo, "failed to read "+name, err)
		}
		return data, nil
	}
	if data, err := read(".npmrc"); err != nil {
		return nil, err
	} else if data != nil {
		r.npmrc(string(data), env)
	}
	if data, err := read("bunfig.toml"); err != nil {
		return nil, err
	} else if data != nil {
		if err := r.bunfig(data, env); err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse bunfig.toml", err)
		}
	}
	if data, err := read(".yarnrc.yml"); err != nil {
		return nil, err
	} else if data != nil {
		if err := r.yarnrc(data, env); err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse .yarnrc.yml", err)
		}
	}
	return r, nil
}

func (r *registries) npmrc(text string, env func(string) (string, bool)) {
	pending := map[string]map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), r.expand(strings.Trim(strings.TrimSpace(v), `"'`), env, false)
		switch {
		case k == "registry":
			r.def = normalizeURL(v)
		case strings.HasPrefix(k, "@") && strings.HasSuffix(k, ":registry"):
			r.scopes[strings.TrimSuffix(k, ":registry")] = normalizeURL(v)
		case strings.HasPrefix(k, "//"):
			i := strings.LastIndex(k, ":")
			if i < 0 {
				continue
			}
			key := credKey(k[:i])
			if pending[key] == nil {
				pending[key] = map[string]string{}
			}
			pending[key][k[i+1:]] = v
		}
	}
	for key, m := range pending {
		var c credential
		switch {
		case m["_authToken"] != "":
			c.token = m["_authToken"]
		case m["_auth"] != "":
			c.basic = m["_auth"]
		case m["username"] != "" && m["_password"] != "":
			pw, err := base64.StdEncoding.DecodeString(m["_password"])
			if err != nil {
				continue
			}
			c.basic = base64.StdEncoding.EncodeToString([]byte(m["username"] + ":" + string(pw)))
		default:
			continue
		}
		r.creds[key] = c
	}
}

func (r *registries) bunfig(data []byte, env func(string) (string, bool)) error {
	var doc struct {
		Install struct {
			Registry any            `toml:"registry"`
			Scopes   map[string]any `toml:"scopes"`
		} `toml:"install"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return err
	}
	apply := func(scope string, v any) (string, bool) {
		switch x := v.(type) {
		case string:
			return normalizeURL(r.expand(x, env, true)), true
		case map[string]any:
			str := func(k string) string { s, _ := x[k].(string); return r.expand(s, env, true) }
			u := str("url")
			if u == "" {
				return "", false
			}
			u = normalizeURL(u)
			var c credential
			if t := str("token"); t != "" {
				c = credential{token: t}
			} else if str("username") != "" {
				c = credential{basic: base64.StdEncoding.EncodeToString([]byte(str("username") + ":" + str("password")))}
			} else {
				return u, true
			}
			// A scope's credentials are its own, even when other scopes use the same registry.
			if scope != "" {
				r.scoped[scope] = scopedCredential{c, u}
			} else {
				r.creds[credKey(u)] = c
			}
			return u, true
		}
		return "", false
	}
	if u, ok := apply("", doc.Install.Registry); ok {
		r.def = u
	}
	for scope, v := range doc.Install.Scopes {
		key := "@" + strings.TrimPrefix(scope, "@")
		if u, ok := apply(key, v); ok {
			r.scopes[key] = u
		}
	}
	return nil
}

func (r *registries) yarnrc(data []byte, env func(string) (string, bool)) error {
	var doc struct {
		Server    string `yaml:"npmRegistryServer"`
		AuthToken string `yaml:"npmAuthToken"`
		AuthIdent string `yaml:"npmAuthIdent"`
		Scopes    map[string]struct {
			Server    string `yaml:"npmRegistryServer"`
			AuthToken string `yaml:"npmAuthToken"`
			AuthIdent string `yaml:"npmAuthIdent"`
		} `yaml:"npmScopes"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	// Credentials are for their own registry, which a scope without a server of its own inherits from the top level.
	set := func(scope, inherit, server, token, ident string) string {
		if server = r.expand(server, env, false); server != "" {
			server = normalizeURL(server)
		} else {
			server = inherit
		}
		var c credential
		if token = r.expand(token, env, false); token != "" {
			c = credential{token: token}
		} else if ident = r.expand(ident, env, false); ident != "" {
			c = credential{basic: base64.StdEncoding.EncodeToString([]byte(ident))}
		} else {
			return server
		}
		if scope != "" {
			r.scoped[scope] = scopedCredential{c, server}
		} else {
			r.creds[credKey(server)] = c
		}
		return server
	}
	base := set("", r.def, doc.Server, doc.AuthToken, doc.AuthIdent)
	if doc.Server != "" {
		r.def = base
	}
	for scope, v := range doc.Scopes {
		key := "@" + strings.TrimPrefix(scope, "@")
		inherit := base
		if existing, ok := r.scopes[key]; ok {
			inherit = existing
		}
		server := set(key, inherit, v.Server, v.AuthToken, v.AuthIdent)
		if v.Server != "" {
			r.scopes[key] = server
		}
	}
	return nil
}

// registryFor is the registry a package is installed from, the one of its scope else the default.
func (r *registries) registryFor(pkg string) string {
	if strings.HasPrefix(pkg, "@") {
		if scope, _, ok := strings.Cut(pkg, "/"); ok {
			if u, ok := r.scopes[scope]; ok {
				return u
			}
		}
	}
	return r.def
}

// registryKey is how a registry identifies a dependency: null for npm's own.
func registryKey(u string) *string {
	if normalizeURL(u) == defaultRegistry {
		return nil
	}
	s := normalizeURL(u)
	return &s
}

// authorizationFor is the Authorization header for a package from a registry: its scope's own credentials when it has
// some, which two scopes of one registry may not share, else those of the registry.
func (r *registries) authorizationFor(pkg, registry string) string {
	if strings.HasPrefix(pkg, "@") {
		if scope, _, ok := strings.Cut(pkg, "/"); ok {
			// Only for the registry they were configured for, which a later file may have moved the scope away from.
			if c, ok := r.scoped[scope]; ok && normalizeURL(c.registry) == normalizeURL(registry) {
				return header(c.credential)
			}
		}
	}
	return r.authorization(registry)
}

func header(c credential) string {
	if c.token != "" {
		return "Bearer " + c.token
	}
	return "Basic " + c.basic
}

// authorization is the Authorization header for requests to a registry, from the credentials configured for its host
// & path, or for a parent path of it, & never for anything else.
func (r *registries) authorization(registry string) string {
	key := credKey(registry)
	for key != "" {
		if c, ok := r.creds[key]; ok {
			return header(c)
		}
		trimmed := strings.TrimRight(key, "/")
		i := strings.LastIndex(trimmed, "/")
		if i < 0 {
			break
		}
		key = trimmed[:i+1]
	}
	return ""
}

// forwardedEnv is the env vars the registry files refer to that are set, for the tools run in the project.
func (r *registries) forwardedEnv() map[string]string {
	out := map[string]string{}
	for k, v := range r.refs {
		if v != "" {
			out[k] = v
		}
	}
	return out
}
