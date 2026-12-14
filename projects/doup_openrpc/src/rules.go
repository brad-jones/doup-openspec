package src

import (
	"encoding/json"
	"math/big"
	"net/url"
	"strings"
)

// resolver follows Reference Objects within a document, reporting those that don't resolve.
type resolver struct {
	t  *tree
	ps *problems
	// schemas are the pointers of the Schema Objects of every param & result found, in the order found.
	schemas []string
}

func newResolver(t *tree, ps *problems) *resolver {
	return &resolver{t: t, ps: ps}
}

func (r *resolver) contentDescriptor(pointer string, value any) (object, bool) {
	cd, ok := r.resolve(pointer, value, "contentDescriptorObject")
	if ok {
		if _, has := cd.value["schema"]; has {
			r.schemas = append(r.schemas, cd.child("schema"))
		}
	}
	return cd, ok
}

// object is an object of the document, written at `at`, possibly as a Reference Object to `target`, where it really
// is.
type object struct {
	at, target string
	value      map[string]any
}

func (o object) byReference() bool { return o.at != o.target }

// member is where a problem about one of the object's members is reported: at the member when the object is written
// inline, else at the reference, which is what the author wrote at this place.
func (o object) member(name string) string {
	if o.byReference() {
		return o.at
	}
	return childPointer(o.at, name)
}

// child is the pointer of a member of the object, where it is in the document.
func (o object) child(tokens ...any) string {
	p := o.target
	for _, t := range tokens {
		switch t := t.(type) {
		case string:
			p = childPointer(p, t)
		case int:
			p = childPointer(p, t)
		}
	}
	return p
}

func (o object) str(name string) (string, bool) {
	s, ok := o.value[name].(string)
	return s, ok
}

func (o object) list(name string) []any {
	l, _ := o.value[name].([]any)
	return l
}

// refTarget turns a Reference Object's `$ref` into the JSON pointer it refers to, & false for one that isn't a local
// reference.
func refTarget(ref string) (string, bool) {
	fragment, ok := strings.CutPrefix(ref, "#")
	if !ok {
		return "", false
	}
	pointer, err := url.PathUnescape(fragment)
	if err != nil || (pointer != "" && !strings.HasPrefix(pointer, "/")) {
		return "", false
	}
	return pointer, true
}

// follow returns the value at pointer, following any Reference Objects, & the pointer of where it really is. It
// reports a reference that doesn't resolve at pointer, & returns false.
func (r *resolver) follow(pointer string, value any) (string, any, bool) {
	target := pointer
	seen := map[string]bool{}
	for {
		obj, _ := value.(map[string]any)
		ref, isRef := obj["$ref"].(string)
		if !isRef {
			return target, value, true
		}
		seen[target] = true
		next, ok := refTarget(ref)
		switch {
		case !ok && strings.HasPrefix(ref, "#"):
			r.ps.add(pointer, "the reference %q is not a valid JSON pointer", ref)
			return "", nil, false
		case !ok:
			r.ps.add(pointer, "the reference %q is outside the document, & references outside the document are not "+
				"supported", ref)
			return "", nil, false
		case seen[next]:
			r.ps.add(pointer, "the reference %q is part of a reference cycle", ref)
			return "", nil, false
		}
		v, found := lookup(r.t.value, next)
		if !found {
			r.ps.add(pointer, "the reference %q does not resolve, there is nothing at %s in the document", ref,
				displayPointer(next))
			return "", nil, false
		}
		target, value = next, v
	}
}

// resolve returns the object written at pointer, following Reference Objects. A referenced object is checked against
// the meta-schema's `$defs` entry for the kind of object it stands for, as the meta-schema only checks objects in the
// places it knows. False when the value isn't an object or a reference doesn't resolve.
func (r *resolver) resolve(pointer string, value any, def string) (object, bool) {
	target, v, ok := r.follow(pointer, value)
	if !ok {
		return object{}, false
	}
	obj, isObj := v.(map[string]any)
	if !isObj {
		return object{}, false
	}
	o := object{at: pointer, target: target, value: obj}
	if o.byReference() {
		for _, p := range validate(compiledMeta().defs[def], obj) {
			r.ps.add(pointer, "the object this refers to, at %s, is not a valid %s: %s at %s", target, def, p.message,
				displayPointer(target+p.pointer))
		}
	}
	return o, true
}

// direction is one list of methods: imports, or exports (written as `exports` or `methods`).
type direction struct {
	key     string
	def     string
	methods []object
	names   map[string]bool
}

// directions resolves the methods of each list in the document.
func (r *resolver) directions() []*direction {
	root, _ := r.t.value.(map[string]any)
	var dirs []*direction
	for _, key := range []string{"imports", "exports", "methods"} {
		list, ok := root[key].([]any)
		if !ok {
			continue
		}
		d := &direction{key: key, def: "exportMethod", names: map[string]bool{}}
		if key == "imports" {
			d.def = "importMethod"
		}
		for i, item := range list {
			if m, ok := r.resolve(childPointer(childPointer("", key), i), item, d.def); ok {
				d.methods = append(d.methods, m)
				if name, ok := m.str("name"); ok {
					d.names[name] = true
				}
			}
		}
		dirs = append(dirs, d)
	}
	return dirs
}

// checkRules checks the rules the meta-schema can't, as listed in SPEC.md's "Rules the Meta-Schema Doesn't Check".
// Each check skips any part of the document too malformed for it to read, as the meta-schema reports those.
func checkRules(r *resolver) {
	for _, d := range r.directions() {
		first := map[string]string{}
		for _, m := range d.methods {
			if name, ok := m.str("name"); ok {
				if at, dup := first[name]; dup {
					r.ps.add(m.member("name"), "method names must be unique within %s, %q is first declared at %s",
						d.key, name, at)
				} else {
					first[name] = m.member("name")
				}
			}
			r.checkMethod(m, d)
		}
	}
	r.checkComponentExamplePairings()
}

func (r *resolver) checkMethod(m object, d *direction) {
	_, hasResult := m.value["result"]

	// Params: unique names, & required ones first.
	_, paramsReadable := m.value["params"].([]any)
	params := map[string]string{}
	optional := ""
	for i, item := range m.list("params") {
		p, ok := r.contentDescriptor(m.child("params", i), item)
		if !ok {
			paramsReadable = false
			continue
		}
		name, ok := p.str("name")
		if !ok {
			paramsReadable = false
			continue
		}
		if at, dup := params[name]; dup {
			r.ps.add(p.member("name"), "param names must be unique within a method, %q is first declared at %s", name, at)
		} else {
			params[name] = p.member("name")
		}
		if required, _ := p.value["required"].(bool); required && optional != "" {
			r.ps.add(p.at, "required params must come before optional ones, but %s is optional", optional)
		} else if !required && optional == "" {
			optional = p.at
		}
	}

	if result, ok := m.value["result"]; ok {
		r.contentDescriptor(m.child("result"), result)
	}

	// Errors: unique codes.
	codes := map[string]string{}
	for i, item := range m.list("errors") {
		e, ok := r.resolve(m.child("errors", i), item, "errorObject")
		if !ok {
			continue
		}
		code, ok := numberKey(e.value["code"])
		if !ok {
			continue
		}
		if at, dup := codes[code]; dup {
			r.ps.add(e.member("code"), "error codes must be unique within a method, %s is first declared at %s", code, at)
		} else {
			codes[code] = e.member("code")
		}
	}

	// Links: each names a method of the same list.
	for i, item := range m.list("links") {
		l, ok := r.resolve(m.child("links", i), item, "linkObject")
		if !ok {
			continue
		}
		if method, ok := l.str("method"); ok && !d.names[method] {
			r.ps.add(l.member("method"), "a link's method must be a method in %s, there is no %q", d.key, method)
		}
	}

	for i, item := range m.list("tags") {
		r.resolve(m.child("tags", i), item, "tagObject")
	}

	// Example pairings: params named after the method's params, & no result for a notification.
	for i, item := range m.list("examples") {
		e, ok := r.resolve(m.child("examples", i), item, "examplePairingObject")
		if !ok {
			continue
		}
		if _, ok := e.value["result"]; ok && !hasResult && e.byReference() {
			r.ps.add(e.at, "a notification's example pairings must not have a result, but the one at %s has", e.target)
		}
		var names map[string]string
		if paramsReadable {
			names = params
		}
		r.checkExamplePairing(e, names)
	}
}

// checkExamplePairing resolves an example pairing's params & result, checking each param is named after one of
// params, the method's params, unless params is nil.
func (r *resolver) checkExamplePairing(e object, params map[string]string) {
	for i, item := range e.list("params") {
		x, ok := r.resolve(e.child("params", i), item, "exampleObject")
		if !ok || params == nil {
			continue
		}
		if name, ok := x.str("name"); ok {
			if _, known := params[name]; !known {
				// A pairing given by reference may suit another method, so the problem is where this method uses it.
				at := x.member("name")
				if e.byReference() {
					at = e.at
				}
				r.ps.add(at, "example params must be named after one of the method's params, & %q isn't", name)
			}
		}
	}
	if result, ok := e.value["result"]; ok {
		r.resolve(e.child("result"), result, "exampleObject")
	}
}

// checkComponentExamplePairings resolves the references in example pairing components, which may be used by any
// method.
func (r *resolver) checkComponentExamplePairings() {
	pairings, _ := lookup(r.t.value, "/components/examplePairings")
	obj, _ := pairings.(map[string]any)
	for _, key := range r.t.keys["/components/examplePairings"] {
		if v, ok := obj[key].(map[string]any); ok {
			at := childPointer("/components/examplePairings", key)
			r.checkExamplePairing(object{at: at, target: at, value: v}, nil)
		}
	}
}

// numberKey returns a JSON number in a canonical form, so equal numbers compare equal, eg: `1000` & `1e3`.
func numberKey(v any) (string, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return "", false
	}
	rat, ok := new(big.Rat).SetString(n.String())
	if !ok {
		return "", false
	}
	return rat.RatString(), true
}
