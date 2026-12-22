package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

type leafKind int

const (
	leafString leafKind = iota
	leafBool
	leafArray
	leafOther
)

// leaf is a scalar or array of a manifest, found by walking its tables, dotted keys & inline tables.
type leaf struct {
	path       []string
	kind       leafKind
	str        string
	truth      bool
	items      []string
	start, end int // the raw value, quotes included
}

type manifestDoc struct {
	leaves []leaf
	// tables are the paths of every `[table]` header, so an empty `[workspace]` is seen.
	tables [][]string
}

// parseManifest walks a TOML document without decoding it, recording where every value is.
func parseManifest(src []byte) (*manifestDoc, error) {
	doc := &manifestDoc{}
	var p unstable.Parser
	p.Reset(src)
	var table []string
	inArray := false
	for p.NextExpression() {
		n := p.Expression()
		switch n.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = keyParts(n.Key())
			inArray = n.Kind == unstable.ArrayTable
			if inArray {
				table = append([]string{"[[]]"}, table...)
			}
			doc.tables = append(doc.tables, slices.Clone(table))
		case unstable.KeyValue:
			doc.add(append(slices.Clone(table), keyParts(n.Key())...), n.Value())
		}
	}
	if err := p.Error(); err != nil {
		return nil, err
	}
	return doc, nil
}

func keyParts(it unstable.Iterator) []string {
	var parts []string
	for it.Next() {
		parts = append(parts, string(it.Node().Data))
	}
	return parts
}

func (d *manifestDoc) add(path []string, v *unstable.Node) {
	l := leaf{path: path, start: int(v.Raw.Offset), end: int(v.Raw.Offset + v.Raw.Length)}
	switch v.Kind {
	case unstable.String:
		l.kind, l.str = leafString, string(v.Data)
	case unstable.Bool:
		l.kind, l.truth = leafBool, string(v.Data) == "true"
	case unstable.Array:
		l.kind = leafArray
		it := v.Children()
		for it.Next() {
			if c := it.Node(); c.Kind == unstable.String {
				l.items = append(l.items, string(c.Data))
			}
		}
	case unstable.InlineTable:
		it := v.Children()
		for it.Next() {
			c := it.Node()
			d.add(append(slices.Clone(path), keyParts(c.Key())...), c.Value())
		}
		return
	default:
		l.kind = leafOther
	}
	d.leaves = append(d.leaves, l)
}

func (d *manifestDoc) hasWorkspace() bool {
	return slices.ContainsFunc(d.tables, func(t []string) bool { return len(t) > 0 && t[0] == "workspace" }) ||
		slices.ContainsFunc(d.leaves, func(l leaf) bool { return len(l.path) > 0 && l.path[0] == "workspace" })
}

func (d *manifestDoc) workspaceExcludes() []string {
	for _, l := range d.leaves {
		if l.kind == leafArray && len(l.path) == 2 && l.path[0] == "workspace" && l.path[1] == "exclude" {
			return l.items
		}
	}
	return nil
}

// declaration is one dependency entry of a manifest.
type declaration struct {
	key        string // the entry's key
	name       string // the crate, `package` when renamed
	registry   string // the alias, empty for the default registry
	requires   string
	start, end int // the requirement's raw value
	table      string
}

var dependencyKinds = []string{
	"dependencies", "dev-dependencies", "dev_dependencies", "build-dependencies", "build_dependencies",
}

// dependencyTable is how many leading path elements make up a dependency table, & which, 0 when it isn't one.
func dependencyTable(path []string) (int, string) {
	switch {
	case len(path) >= 1 && slices.Contains(dependencyKinds, path[0]):
		return 1, path[0]
	case len(path) >= 3 && path[0] == "target" && slices.Contains(dependencyKinds, path[2]):
		return 3, "target." + path[1] + "." + path[2]
	case len(path) >= 2 && path[0] == "workspace" && path[1] == "dependencies":
		return 2, "workspace.dependencies"
	}
	return 0, ""
}

// declarations are the entries of the manifest's dependency tables that name a version, in source order. Entries that
// aren't remote updates (inherited from the workspace, path or git) are left out.
func (d *manifestDoc) declarations() ([]declaration, error) {
	type entry struct {
		table, key string
		fields     map[string]leaf
		order      int
	}
	var entries []*entry
	index := map[string]*entry{}
	for i, l := range d.leaves {
		n, table := dependencyTable(l.path)
		if n == 0 || len(l.path) <= n || len(l.path) > n+2 {
			continue
		}
		id := table + "\x00" + l.path[n]
		e := index[id]
		if e == nil {
			e = &entry{table: table, key: l.path[n], fields: map[string]leaf{}, order: i}
			index[id] = e
			entries = append(entries, e)
		}
		field := ""
		if len(l.path) == n+2 {
			field = l.path[n+1]
		}
		e.fields[field] = l
	}
	var decls []declaration
	for _, e := range entries {
		if short, ok := e.fields[""]; ok {
			if short.kind != leafString {
				return nil, fmt.Errorf("dependency %q: the requirement isn't a string", e.key)
			}
			decls = append(decls, declaration{
				key: e.key, name: e.key, requires: short.str, start: short.start, end: short.end, table: e.table,
			})
			continue
		}
		if w, ok := e.fields["workspace"]; ok && w.kind == leafBool && w.truth {
			continue
		}
		if _, ok := e.fields["path"]; ok {
			continue
		}
		if _, ok := e.fields["git"]; ok {
			continue
		}
		v, ok := e.fields["version"]
		if !ok {
			continue
		}
		if v.kind != leafString {
			return nil, fmt.Errorf("dependency %q: the version isn't a string", e.key)
		}
		decl := declaration{key: e.key, name: e.key, requires: v.str, start: v.start, end: v.end, table: e.table}
		if pkg, ok := e.fields["package"]; ok && pkg.kind == leafString {
			decl.name = pkg.str
		}
		if reg, ok := e.fields["registry"]; ok && reg.kind == leafString {
			if reg.str != "crates-io" { // the built-in name of the default registry
				decl.registry = reg.str
			}
		}
		decls = append(decls, decl)
	}
	return decls, nil
}

type edit struct {
	start, end int
	text       string
}

// applyEdits replaces the byte ranges of src, keeping every other byte.
func applyEdits(src []byte, edits []edit) []byte {
	slices.SortFunc(edits, func(a, b edit) int { return b.start - a.start })
	out := slices.Clone(src)
	for _, e := range edits {
		out = append(out[:e.start], append([]byte(e.text), out[e.end:]...)...)
	}
	return out
}

// quoted writes a requirement as a string, in the quote style of the raw value it replaces.
func quoted(raw []byte, text string) string {
	if len(raw) > 0 && raw[0] == '\'' {
		return "'" + text + "'"
	}
	return `"` + strings.ReplaceAll(text, `"`, `\"`) + `"`
}
