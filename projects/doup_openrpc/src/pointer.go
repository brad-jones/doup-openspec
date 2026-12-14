package src

import (
	"strconv"
	"strings"
)

var (
	pointerEscaper   = strings.NewReplacer("~", "~0", "/", "~1")
	pointerUnescaper = strings.NewReplacer("~1", "/", "~0", "~")
)

// childPointer is the JSON pointer of a member (a string token) or item (an int token) of the value at pointer.
func childPointer[T string | int](pointer string, token T) string {
	switch t := any(token).(type) {
	case int:
		return pointer + "/" + strconv.Itoa(t)
	default:
		return pointer + "/" + pointerEscaper.Replace(t.(string))
	}
}

func joinPointer(tokens []string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteString("/")
		b.WriteString(pointerEscaper.Replace(t))
	}
	return b.String()
}

func parentPointer(pointer string) string {
	if i := strings.LastIndex(pointer, "/"); i >= 0 {
		return pointer[:i]
	}
	return ""
}

func splitPointer(pointer string) []string {
	if pointer == "" {
		return nil
	}
	tokens := strings.Split(pointer[1:], "/")
	for i, t := range tokens {
		tokens[i] = pointerUnescaper.Replace(t)
	}
	return tokens
}

// lookup returns the value pointer points at in value, & whether it exists.
func lookup(value any, pointer string) (any, bool) {
	if pointer != "" && !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	for _, token := range splitPointer(pointer) {
		switch v := value.(type) {
		case map[string]any:
			child, ok := v[token]
			if !ok {
				return nil, false
			}
			value = child
		case []any:
			i, err := strconv.Atoi(token)
			if err != nil || i < 0 || i >= len(v) || strconv.Itoa(i) != token {
				return nil, false
			}
			value = v[i]
		default:
			return nil, false
		}
	}
	return value, true
}
