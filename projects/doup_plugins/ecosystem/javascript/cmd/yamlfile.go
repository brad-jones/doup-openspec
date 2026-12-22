package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"go.yaml.in/yaml/v3"
)

// yamlDecls lists the registry dependencies declared in a pnpm-workspace.yaml or .yarnrc.yml: the definitions of its
// catalogs, & of its overrides when it has them.
func yamlDecls(file string, data []byte, withOverrides bool) ([]decl, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+file, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	top := doc.Content[0]
	var out []decl
	flat := func(path []string, byOverride bool) {
		m := lookup(top, path)
		if m == nil || m.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			k, v := m.Content[i], m.Content[i+1]
			if v.Kind != yaml.ScalarNode {
				continue
			}
			name := k.Value
			if byOverride {
				name = overrideName(name)
			}
			n, prefix, rng, ok := classify(name, v.Value)
			if !ok {
				continue
			}
			out = append(out, decl{
				file: file, path: append(append([]string{}, path...), k.Value), alias: k.Value, name: n, prefix: prefix,
				rng: rng, at: &yamlPos{line: v.Line, col: v.Column, value: v.Value},
			})
		}
	}
	flat([]string{"catalog"}, false)
	if cats := lookup(top, []string{"catalogs"}); cats != nil && cats.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(cats.Content); i += 2 {
			flat([]string{"catalogs", cats.Content[i].Value}, false)
		}
	}
	if withOverrides {
		flat([]string{"overrides"}, true)
	}
	return out, nil
}

// yamlPos is where a scalar starts, as yaml.v3 reports it.
type yamlPos struct {
	line, col int
	value     string
}

func lookup(m *yaml.Node, path []string) *yaml.Node {
	for _, key := range path {
		if m == nil || m.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				next = m.Content[i+1]
				break
			}
		}
		m = next
	}
	return m
}

type yamlEdit struct {
	pos yamlPos
	to  string
}

// editYAML splices new scalar values into the text at the positions yaml.v3 found them, so comments, indentation &
// quoting survive.
func editYAML(file string, data []byte, edits []yamlEdit) ([]byte, error) {
	lines := strings.SplitAfter(string(data), "\n")
	type splice struct {
		start, end int
		to         string
	}
	var splices []splice
	for _, e := range edits {
		if e.pos.line < 1 || e.pos.line > len(lines) {
			return nil, fmt.Errorf("%s:%d is out of range", file, e.pos.line)
		}
		offset := 0
		for _, l := range lines[:e.pos.line-1] {
			offset += len(l)
		}
		line := lines[e.pos.line-1]
		byteCol := 0
		for i := 1; i < e.pos.col; i++ {
			_, n := utf8.DecodeRuneInString(line[byteCol:])
			byteCol += n
		}
		start := offset + byteCol
		text := string(data[start:])
		switch {
		case strings.HasPrefix(text, e.pos.value):
			splices = append(splices, splice{start, start + len(e.pos.value), e.to})
		case len(text) > 0 && (text[0] == '"' || text[0] == '\'') && strings.HasPrefix(text[1:], e.pos.value+text[:1]):
			splices = append(splices, splice{start + 1, start + 1 + len(e.pos.value), e.to})
		default:
			return nil, fmt.Errorf("%s:%d: can't locate %q to edit it", file, e.pos.line, e.pos.value)
		}
	}
	sort.Slice(splices, func(i, j int) bool { return splices[i].start > splices[j].start })
	out := string(data)
	for _, s := range splices {
		out = out[:s.start] + s.to + out[s.end:]
	}
	return []byte(out), nil
}
