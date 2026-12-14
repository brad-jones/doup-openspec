package src

import (
	"strings"
	"unicode"
)

// goTarget generates Go bindings, which use the doup_jsonrpc runtime.
type goTarget struct{}

const (
	goTypesFile     = "bindings_types.go"
	goMethodsFile   = "bindings_methods.go"
	goComponentFile = "bindings_component.go"
	goPeerFile      = "bindings_peer.go"
	goDocumentFile  = "bindings_document.go"
)

func (goTarget) files() []string {
	return []string{goTypesFile, goMethodsFile, goComponentFile, goPeerFile, goDocumentFile}
}

func (goTarget) protocol() map[string][]string {
	return map[string][]string{
		"transport":     {"stdio"},
		"framing":       {"content-length"},
		"serialization": {"json"},
	}
}

// validField is whether encoding/json accepts name in a struct tag.
func (goTarget) validField(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c) && !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}
