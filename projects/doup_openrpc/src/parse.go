package src

import (
	"encoding/json"
	"errors"
	"math/big"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Format is the syntax a document is written in.
type Format int

const (
	YAML Format = iota + 1
	JSON
)

func (f Format) String() string {
	switch f {
	case YAML:
		return "YAML"
	case JSON:
		return "JSON"
	}
	return "Format(" + strconv.Itoa(int(f)) + ")"
}

// FormatOf chooses a document's format by its file extension: `.json`, `.yaml` or `.yml`.
func FormatOf(path string) (Format, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		return YAML, nil
	case ".json":
		return JSON, nil
	}
	return 0, &UnsupportedExtensionError{Path: path}
}

// tree is a parsed document: the JSON value it represents, & where each part of it is written.
type tree struct {
	// value is made of map[string]any, []any, string, json.Number, bool & nil.
	value any
	// keys are the members of every object, by the object's pointer, in the order they are written.
	keys map[string][]string
}

// YAML 1.2's core schema. go-yaml also resolves some YAML 1.1 forms, eg: `1_000` as an int or `2001-12-14` as a
// timestamp, which YAML 1.2 reads as strings.
var (
	coreInt   = regexp.MustCompile(`^(?:[-+]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+)$`)
	coreFloat = regexp.MustCompile(`^[-+]?(?:\.[0-9]+|[0-9]+(?:\.[0-9]*)?)(?:[eE][-+]?[0-9]+)?$`)
	coreInf   = regexp.MustCompile(`^(?:[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	jsonNum   = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][-+]?[0-9]+)?$`)
)

// parseTree parses a document into the JSON value it represents, recording every problem that stops it mapping onto
// JSON: invalid syntax, non-string or duplicate keys & values with no JSON equivalent. The JSON value is nil when the
// document couldn't be parsed at all.
func parseTree(data []byte, format Format, ps *problems) *tree {
	if format == JSON && !json.Valid(data) {
		var v any
		err := json.Unmarshal(data, &v)
		pos := position{1, 1}
		if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
			pos = offsetPosition(data, int(syntax.Offset))
		}
		ps.addAt("", pos, "the file is not valid JSON: %v", err)
		return nil
	}

	var node yaml.Node
	if err := yaml.Load(data, &node); err != nil {
		if loadErr, ok := errors.AsType[*yaml.LoadError](err); ok && loadErr.Mark.Line > 0 {
			ps.addAt("", position{loadErr.Mark.Line, max(loadErr.Mark.Column, 1)}, "the file is not valid %s: %s",
				format, loadErr.Message)
		} else if strings.Contains(err.Error(), "no documents") {
			ps.addAt("", position{1, 1}, "the file is empty")
		} else {
			ps.addAt("", position{1, 1}, "the file is not valid %s: %v", format, err)
		}
		return nil
	}
	root := &node
	if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
		root = root.Content[0]
	}

	c := converter{ps: ps, keys: map[string][]string{}, active: map[*yaml.Node]bool{}}
	value := c.convert(root, "")
	return &tree{value: value, keys: c.keys}
}

type converter struct {
	ps   *problems
	keys map[string][]string
	// active are the anchors being converted, to catch an alias inside the value it refers to.
	active map[*yaml.Node]bool
}

func (c *converter) convert(n *yaml.Node, pointer string) any {
	if _, ok := c.ps.positions[pointer]; !ok {
		c.ps.positions[pointer] = position{n.Line, n.Column}
	}
	switch n.Kind {
	case yaml.AliasNode:
		if c.active[n.Alias] {
			c.ps.add(pointer, "an alias must not refer to a value that contains it")
			return nil
		}
		return c.convert(n.Alias, pointer)
	case yaml.MappingNode:
		c.active[n] = true
		defer delete(c.active, n)
		obj := make(map[string]any, len(n.Content)/2)
		keys := make([]string, 0, len(n.Content)/2)
		firstLine := map[string]int{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			keyNode, valueNode := n.Content[i], n.Content[i+1]
			if keyNode.Kind == yaml.AliasNode && keyNode.Alias != nil {
				keyNode = keyNode.Alias
			}
			key, ok := scalarKey(keyNode)
			child := childPointer(pointer, keyNode.Value)
			if !ok {
				c.ps.addAt(child, position{keyNode.Line, keyNode.Column},
					"mapping keys must be strings, quote %q to make it one", keyNode.Value)
				continue
			}
			child = childPointer(pointer, key)
			if line, dup := firstLine[key]; dup {
				c.ps.addAt(child, position{keyNode.Line, keyNode.Column},
					"keys must be unique within an object, %q is first written at line %d", key, line)
				continue
			}
			firstLine[key] = keyNode.Line
			keys = append(keys, key)
			obj[key] = c.convert(valueNode, child)
		}
		c.keys[pointer] = keys
		return obj
	case yaml.SequenceNode:
		c.active[n] = true
		defer delete(c.active, n)
		arr := make([]any, len(n.Content))
		for i, item := range n.Content {
			arr[i] = c.convert(item, childPointer(pointer, i))
		}
		return arr
	case yaml.ScalarNode:
		value, err := scalarValue(n)
		if err != "" {
			c.ps.add(pointer, "%s", err)
		}
		return value
	}
	c.ps.add(pointer, "value is not a JSON value")
	return nil
}

// scalarKey returns a mapping key as a string, & false if the key isn't one, eg: an unquoted `true`.
func scalarKey(n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		return "", false
	}
	if n.ShortTag() == "!!merge" {
		return n.Value, true // YAML 1.2 has no merge keys, so `<<` is a plain string.
	}
	value, err := scalarValue(n)
	s, ok := value.(string)
	return s, ok && err == ""
}

// scalarValue resolves a scalar as YAML 1.2's core schema does, returning a message when it has no JSON equivalent.
func scalarValue(n *yaml.Node) (any, string) {
	explicit := n.Style&yaml.TaggedStyle != 0
	switch tag := n.ShortTag(); tag {
	case "!!str", "!!merge":
		return n.Value, ""
	case "!!null":
		return nil, ""
	case "!!bool":
		if b, err := strconv.ParseBool(n.Value); err == nil {
			return b, ""
		}
	case "!!int":
		if coreInt.MatchString(n.Value) {
			return intNumber(n.Value), ""
		}
	case "!!float":
		if coreInf.MatchString(n.Value) {
			return nil, "value is not a JSON value: JSON has no infinity or NaN"
		}
		if coreFloat.MatchString(n.Value) || coreInt.MatchString(n.Value) {
			return floatNumber(n.Value), ""
		}
	case "!!timestamp":
	default:
		return nil, "value is not a JSON value: its tag " + tag + " has no JSON equivalent"
	}
	if explicit {
		return nil, "value is not a JSON value: " + strconv.Quote(n.Value) + " is not a valid " + n.ShortTag()
	}
	return n.Value, ""
}

func intNumber(s string) json.Number {
	if jsonNum.MatchString(s) {
		return json.Number(s)
	}
	digits, base := strings.TrimPrefix(s, "+"), 10
	if rest, ok := strings.CutPrefix(digits, "0o"); ok {
		digits, base = rest, 8
	} else if rest, ok := strings.CutPrefix(digits, "0x"); ok {
		digits, base = rest, 16
	}
	i, _ := new(big.Int).SetString(digits, base)
	return json.Number(i.String())
}

func floatNumber(s string) json.Number {
	if jsonNum.MatchString(s) {
		return json.Number(s)
	}
	f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		return json.Number("0")
	}
	return json.Number(f.Text('g', -1))
}

func offsetPosition(data []byte, offset int) position {
	offset = min(max(offset, 0), len(data))
	before := data[:offset]
	line := strings.Count(string(before), "\n") + 1
	column := offset - strings.LastIndex(string(before), "\n")
	return position{line, max(column, 1)}
}
