package main

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	"go.yaml.in/yaml/v3"
)

// lockReader reads the versions a lock file locks.
type lockReader interface {
	// locked is the version the declaration `alias: spec` of the workspace member at memberDir (relative to the lock
	// file, "" for its root) is locked at, if the lock file holds it as the registry package `name`.
	locked(memberDir, alias, name, spec string) (string, bool)
}

func validVersion(v string) bool {
	_, err := semver.StrictNewVersion(v)
	return err == nil
}

// stripJSONC removes comments & trailing commas, so bun.lock can be read as JSON.
func stripJSONC(data []byte) []byte {
	var out bytes.Buffer
	inStr := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case inStr:
			out.WriteByte(c)
			if c == '\\' && i+1 < len(data) {
				i++
				out.WriteByte(data[i])
			} else if c == '"' {
				inStr = false
			}
		case c == '"':
			inStr = true
			out.WriteByte(c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out.WriteByte('\n')
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && (data[i] != '*' || data[i+1] != '/') {
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(data) && strings.ContainsRune(" \t\r\n", rune(data[j])) {
				j++
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
			out.WriteByte(c)
		default:
			out.WriteByte(c)
		}
	}
	return out.Bytes()
}

type bunLock struct {
	Workspaces map[string]struct {
		Name string `json:"name"`
	} `json:"workspaces"`
	Packages map[string][]json.RawMessage `json:"packages"`
}

func parseBunLock(data []byte) (lockReader, error) {
	var l bunLock
	if err := json.Unmarshal(stripJSONC(data), &l); err != nil {
		return nil, err
	}
	return l, nil
}

func (l bunLock) locked(dir, alias, name, _ string) (string, bool) {
	keys := []string{alias}
	if ws := l.Workspaces[dir].Name; dir != "" && ws != "" {
		keys = []string{ws + "/" + alias, alias}
	}
	for _, key := range keys {
		raw := l.Packages[key]
		if len(raw) == 0 {
			continue
		}
		var res string
		if json.Unmarshal(raw[0], &res) != nil {
			continue
		}
		at := strings.LastIndex(res, "@")
		if at <= 0 || res[:at] != name {
			continue
		}
		return res[at+1:], validVersion(res[at+1:])
	}
	return "", false
}

type npmLock struct {
	Packages map[string]struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"packages"`
	Dependencies map[string]struct {
		Version string `json:"version"`
	} `json:"dependencies"`
}

func parseNpmLock(data []byte) (lockReader, error) {
	var l npmLock
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	return l, nil
}

func (l npmLock) locked(dir, alias, name, _ string) (string, bool) {
	for d := dir; ; d = path.Dir(d) {
		if d == "." {
			d = ""
		}
		if e, ok := l.Packages[path.Join(d, "node_modules", alias)]; ok {
			if (e.Name == "" && alias == name) || e.Name == name {
				return e.Version, validVersion(e.Version)
			}
		}
		if d == "" {
			break
		}
	}
	if e, ok := l.Dependencies[alias]; ok && alias == name {
		return e.Version, validVersion(e.Version)
	}
	return "", false
}

type pnpmDep struct{ version string }

func (d *pnpmDep) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		d.version = n.Value
		return nil
	}
	var m struct {
		Version string `yaml:"version"`
	}
	if err := n.Decode(&m); err != nil {
		return err
	}
	d.version = m.Version
	return nil
}

type pnpmImporter struct {
	Dependencies         map[string]pnpmDep `yaml:"dependencies"`
	DevDependencies      map[string]pnpmDep `yaml:"devDependencies"`
	OptionalDependencies map[string]pnpmDep `yaml:"optionalDependencies"`
}

type pnpmLock struct {
	Importers    map[string]pnpmImporter       `yaml:"importers"`
	Catalogs     map[string]map[string]pnpmDep `yaml:"catalogs"`
	pnpmImporter `yaml:",inline"`
}

func parsePnpmLock(data []byte) (lockReader, error) {
	var l pnpmLock
	if err := yaml.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	return l, nil
}

var peerSuffix = regexp.MustCompile(`\(.*$`)

// cleanPnpmVersion reads the version out of what pnpm records, in any of its lock file formats: `1.0.0`,
// `1.0.0(peer@1.0.0)`, `bar@1.0.0`, `/bar/1.0.0` & `1.0.0_peer@1.0.0`. It is empty when that is another package.
func cleanPnpmVersion(raw, alias, name string) string {
	v := peerSuffix.ReplaceAllString(raw, "")
	if rest, ok := strings.CutPrefix(v, "/"); ok {
		slash := strings.LastIndex(rest, "/")
		if slash < 0 || rest[:slash] != name {
			return ""
		}
		v = rest[slash+1:]
	} else if v != "" && v[0] >= '0' && v[0] <= '9' {
		// A plain version, possibly with a legacy `_peer@x` suffix whose `@` isn't a name separator.
		if alias != name {
			return ""
		}
	} else if at := strings.Index(v[min(1, len(v)):], "@") + 1; at > 0 {
		if v[:at] != name {
			return ""
		}
		v = v[at+1:]
	} else if alias != name {
		return ""
	}
	core, _, _ := strings.Cut(v, "_")
	return core
}

// catalogLocked is the version a catalog entry is locked at, which pnpm records apart from its consumers.
func (l pnpmLock) catalogLocked(catalog, name string) (string, bool) {
	v := cleanPnpmVersion(l.Catalogs[catalog][name].version, name, name)
	return v, v != "" && validVersion(v)
}

func (l pnpmLock) locked(dir, alias, name, _ string) (string, bool) {
	imp, ok := l.Importers[dir]
	if !ok && dir == "" {
		imp, ok = l.Importers["."]
	}
	if !ok {
		imp = l.pnpmImporter
	}
	for _, section := range []map[string]pnpmDep{imp.Dependencies, imp.DevDependencies, imp.OptionalDependencies} {
		dep, ok := section[alias]
		if !ok {
			continue
		}
		v := cleanPnpmVersion(dep.version, alias, name)
		return v, v != "" && validVersion(v)
	}
	return "", false
}

// keyedLock holds yarn's lock entries by the `name@range` descriptors they answer.
type keyedLock struct {
	versions map[string]string
	berry    bool
}

func parseYarn1Lock(data []byte) (lockReader, error) {
	l := keyedLock{versions: map[string]string{}}
	var keys []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case !strings.HasPrefix(line, " "):
			keys = nil
			for _, k := range strings.Split(strings.TrimSuffix(line, ":"), ",") {
				keys = append(keys, strings.Trim(strings.TrimSpace(k), `"`))
			}
		case strings.HasPrefix(line, "  version "):
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "  version ")), `"`)
			for _, k := range keys {
				l.versions[k] = v
			}
		}
	}
	return l, nil
}

func parseYarnBerryLock(data []byte) (lockReader, error) {
	var entries map[string]struct {
		Version string `yaml:"version"`
	}
	if err := yaml.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	l := keyedLock{versions: map[string]string{}, berry: true}
	for keys, e := range entries {
		for _, k := range strings.Split(keys, ",") {
			l.versions[strings.Trim(strings.TrimSpace(k), `"`)] = e.Version
		}
	}
	return l, nil
}

func (l keyedLock) locked(_, alias, _, spec string) (string, bool) {
	candidates := []string{alias + "@" + spec}
	if l.berry && !strings.HasPrefix(spec, "npm:") {
		candidates = []string{alias + "@npm:" + spec}
	}
	for _, c := range candidates {
		if v, ok := l.versions[c]; ok {
			return v, validVersion(v)
		}
	}
	return "", false
}

// isBerryLock tells Yarn Berry's lock file from Classic's.
func isBerryLock(data []byte) bool {
	return bytes.Contains(data, []byte("\n__metadata:")) || bytes.HasPrefix(data, []byte("__metadata:"))
}
