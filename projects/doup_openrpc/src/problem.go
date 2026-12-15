package src

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Problem is one reason a document is invalid, or one reason a value fails a method's schema (see Method.CheckParam).
type Problem struct {
	// Pointer is the JSON pointer of the value the problem concerns, eg: `/exports/1/name`. Empty for the whole
	// document, or the whole value checked.
	Pointer string
	// Line & Column locate the value in the file, both from 1. A problem about a member that is missing, eg:
	// `/info/title`, is located at its nearest existing parent. Both are 0 for a problem with a checked value.
	Line, Column int
	// Message says which rule the document, or the value, breaks.
	Message string
}

func (p Problem) String() string {
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s", cmp.Or(p.Pointer, "(value)"), p.Message)
	}
	return fmt.Sprintf("%d:%d: %s: %s", p.Line, p.Column, displayPointer(p.Pointer), p.Message)
}

func displayPointer(pointer string) string {
	if pointer == "" {
		return "(document)"
	}
	return pointer
}

// InvalidDocumentError is returned for a document that breaks any rule of the standard. It lists every problem found,
// sorted by position.
type InvalidDocumentError struct {
	// Name is the document's file name, or the name given to Parse.
	Name     string
	Problems []Problem
}

func (e *InvalidDocumentError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "invalid document %q, %d problem(s):", e.Name, len(e.Problems))
	for _, p := range e.Problems {
		fmt.Fprintf(&b, "\n  %s:%s", e.Name, p)
	}
	return b.String()
}

// UnsupportedExtensionError is returned when a document's file name doesn't end in `.json`, `.yaml` or `.yml`.
type UnsupportedExtensionError struct {
	Path string
}

func (e *UnsupportedExtensionError) Error() string {
	return fmt.Sprintf("unsupported document file extension %q, a document must be a .json, .yaml or .yml file", e.Path)
}

// problems collects the problems found in a document, locating each in the file.
type problems struct {
	positions map[string]position
	list      []Problem
}

type position struct{ line, column int }

// add records a problem at pointer, located at the value it points at or its nearest existing parent.
func (ps *problems) add(pointer, format string, args ...any) {
	ps.addAt(pointer, ps.locate(pointer), format, args...)
}

func (ps *problems) addAt(pointer string, pos position, format string, args ...any) {
	ps.list = append(ps.list, Problem{
		Pointer: pointer,
		Line:    pos.line,
		Column:  pos.column,
		Message: fmt.Sprintf(format, args...),
	})
}

func (ps *problems) locate(pointer string) position {
	for {
		if pos, ok := ps.positions[pointer]; ok {
			return pos
		}
		if pointer == "" {
			return position{1, 1}
		}
		pointer = parentPointer(pointer)
	}
}

func (ps *problems) hasProblemUnder(pointer string) bool {
	for _, p := range ps.list {
		if p.Pointer == pointer || strings.HasPrefix(p.Pointer, pointer+"/") {
			return true
		}
	}
	return false
}

// sorted returns every problem once, in the order they appear in the file.
func (ps *problems) sorted() []Problem {
	list := slices.Clone(ps.list)
	slices.SortStableFunc(list, func(a, b Problem) int {
		return cmp.Or(
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Pointer, b.Pointer),
			cmp.Compare(a.Message, b.Message),
		)
	})
	return slices.Compact(list)
}
