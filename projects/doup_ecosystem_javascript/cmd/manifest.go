package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// decl is one declaration of a dependency's range in a manifest, & where it is, so it can be rewritten in place.
type decl struct {
	file   string   // workspace relative path of the file holding it
	path   []string // keys leading to its value inside the file
	alias  string   // the name the package manager knows it by, eg: `foo` for `"foo": "npm:bar@^1"`
	name   string   // the registry package, `bar` for that alias
	prefix string   // `npm:bar@` for an alias, else empty
	rng    string   // the declared range, without prefix
	peer   bool
	at     *yamlPos // where the value is in a YAML file, nil in JSON
}

func (d decl) spec() string { return d.prefix + d.rng }

var unsupportedSpecs = []string{
	"workspace:", "catalog:", "file:", "link:", "portal:", "patch:", "git+", "git:", "github:", "gitlab:",
	"bitbucket:", "gist:", "http:", "https:", "ssh:", "jsr:", "$", "-",
}

// classify splits a declared spec into the registry package & range. It reports false for anything that isn't a
// version range from a registry.
func classify(alias, spec string) (name, prefix, rng string, ok bool) {
	spec = strings.TrimSpace(spec)
	for _, p := range unsupportedSpecs {
		if strings.HasPrefix(spec, p) {
			return "", "", "", false
		}
	}
	name = alias
	if rest, found := strings.CutPrefix(spec, "npm:"); found {
		at := strings.LastIndex(rest, "@")
		if at <= 0 {
			return "", "", "", false
		}
		name, prefix, spec = rest[:at], "npm:"+rest[:at]+"@", rest[at+1:]
	}
	if strings.Contains(spec, "/") || spec == "" {
		return "", "", "", false
	}
	if _, ok := parseRange(spec); !ok {
		return "", "", "", false
	}
	return name, prefix, spec, true
}

// overrideName is the package an `overrides` or `resolutions` key is about: `a/**/b`, `b@^1` & `@s/b` are all `b` or
// `@s/b`.
func overrideName(key string) string {
	// pnpm's `parent>child` selectors override the child, not the parent.
	if loc := selectorSep.FindAllStringIndex(key, -1); len(loc) > 0 {
		key = key[loc[len(loc)-1][1]:]
	}
	for i := 1; i < len(key); i++ {
		if key[i] == '@' && key[i-1] != '/' {
			key = key[:i]
			break
		}
	}
	parts := strings.Split(key, "/")
	last := parts[len(parts)-1]
	if len(parts) >= 2 && strings.HasPrefix(parts[len(parts)-2], "@") {
		return parts[len(parts)-2] + "/" + last
	}
	return last
}

// selectorSep is the `>` between the parent & child of a pnpm override selector, not one that starts a range.
var selectorSep = regexp.MustCompile(`[^@<>=^~ ]>`)

var jsonSections = []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"}

// manifestDecls lists the registry dependencies declared in a package.json.
func manifestDecls(file string, data []byte) ([]decl, error) {
	if !gjson.ValidBytes(data) {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+file, fmt.Errorf("invalid JSON"))
	}
	root := gjson.ParseBytes(data)
	var out []decl
	add := func(path []string, alias, name string, value gjson.Result, peer bool) {
		if value.Type != gjson.String {
			return
		}
		n, prefix, rng, ok := classify(name, value.String())
		if !ok {
			return
		}
		out = append(out, decl{file: file, path: path, alias: alias, name: n, prefix: prefix, rng: rng, peer: peer})
	}
	flat := func(path []string, peer bool, byOverride bool) {
		obj := root.Get(joinPath(path))
		if !obj.IsObject() {
			return
		}
		obj.ForEach(func(k, v gjson.Result) bool {
			name := k.String()
			if byOverride {
				name = overrideName(name)
			}
			add(append(append([]string{}, path...), k.String()), k.String(), name, v, peer)
			return true
		})
	}
	for _, s := range jsonSections {
		flat([]string{s}, s == "peerDependencies", false)
	}
	flat([]string{"resolutions"}, false, true)
	flat([]string{"pnpm", "overrides"}, false, true)
	var nested func(path []string, parent string, obj gjson.Result)
	nested = func(path []string, parent string, obj gjson.Result) {
		obj.ForEach(func(k, v gjson.Result) bool {
			p := append(append([]string{}, path...), k.String())
			switch {
			case v.IsObject():
				nested(p, overrideName(k.String()), v)
			case k.String() == ".":
				add(p, parent, parent, v, false)
			default:
				add(p, k.String(), overrideName(k.String()), v, false)
			}
			return true
		})
	}
	if o := root.Get("overrides"); o.IsObject() {
		nested([]string{"overrides"}, "", o)
	}
	for _, base := range [][]string{{}, {"workspaces"}} {
		if len(base) > 0 && !root.Get("workspaces").IsObject() {
			continue
		}
		flat(append(append([]string{}, base...), "catalog"), false, false)
		cats := root.Get(joinPath(append(append([]string{}, base...), "catalogs")))
		if cats.IsObject() {
			cats.ForEach(func(k, _ gjson.Result) bool {
				flat(append(append([]string{}, base...), "catalogs", k.String()), false, false)
				return true
			})
		}
	}
	return out, nil
}

func escapeKey(k string) string {
	var b strings.Builder
	for _, r := range k {
		plain := r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-')
		if !plain {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func joinPath(path []string) string {
	parts := make([]string, len(path))
	for i, p := range path {
		parts[i] = escapeKey(p)
	}
	return strings.Join(parts, ".")
}

// setJSON replaces the string at path, touching nothing else of the document.
func setJSON(data []byte, path []string, value string) ([]byte, error) {
	if len(path) == 0 {
		return nil, fmt.Errorf("empty path")
	}
	return sjson.SetBytes(data, joinPath(path), value)
}

// jsonField is a top-level string field of a manifest, eg: `packageManager` or `name`.
func jsonField(data []byte, field string) string {
	return gjson.GetBytes(data, escapeKey(field)).String()
}

// workspacePatterns of a manifest: `workspaces` as an array, or as an object with `packages`.
func workspacePatterns(data []byte) []string {
	w := gjson.GetBytes(data, "workspaces")
	if w.IsObject() {
		w = w.Get("packages")
	}
	var out []string
	for _, p := range w.Array() {
		out = append(out, p.String())
	}
	return out
}
