package src

import (
	"bytes"
	"encoding/json"
	"slices"
)

// encodeJSON encodes the value at pointer in t as compact JSON, writing each object's members in the order they are
// written in the document.
func (t *tree) encodeJSON(buf *bytes.Buffer, value any, pointer string) {
	switch v := value.(type) {
	case map[string]any:
		keys, ok := t.keys[pointer]
		if !ok {
			keys = make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			slices.Sort(keys)
		}
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeJSONString(buf, k)
			buf.WriteByte(':')
			t.encodeJSON(buf, v[k], childPointer(pointer, k))
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			t.encodeJSON(buf, item, childPointer(pointer, i))
		}
		buf.WriteByte(']')
	case string:
		writeJSONString(buf, v)
	case json.Number:
		buf.WriteString(v.String())
	case bool:
		if v {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	default:
		buf.WriteString("null")
	}
}

func writeJSONString(buf *bytes.Buffer, s string) {
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	buf.Truncate(buf.Len() - 1) // Encode ends with a newline.
}
