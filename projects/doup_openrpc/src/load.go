package src

import (
	"os"
)

// Load reads a document from a `.json`, `.yaml` or `.yml` file & checks it against every rule of the standard. A
// document that breaks any rule gives an *InvalidDocumentError listing every problem found.
func Load(path string) (*Document, error) {
	format, err := FormatOf(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data, format, path)
}

// Parse reads a document from data, in the given format, & checks it against every rule of the standard. name names
// the document in errors, eg: its file name.
func Parse(data []byte, format Format, name string) (*Document, error) {
	ps := &problems{positions: map[string]position{}}
	t := parseTree(data, format, ps)
	if t == nil {
		return nil, &InvalidDocumentError{Name: name, Problems: ps.sorted()}
	}

	// 1. The meta-schema.
	for _, p := range validate(compiledMeta().root, t.value) {
		ps.add(p.pointer, "%s", p.message)
	}
	// 2. & 3. The rules the meta-schema can't check, including those of referenced objects. They run even when the
	// meta-schema found problems, so every problem is reported at once.
	r := newResolver(t, ps)
	checkRules(r)
	// 4. `$ref`s in Schema Objects.
	checkSchemaRefs(r)

	if len(ps.list) > 0 {
		return nil, &InvalidDocumentError{Name: name, Problems: ps.sorted()}
	}
	return newDocument(t, r, name), nil
}
