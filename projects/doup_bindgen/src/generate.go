package src

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
)

// Options says what to generate.
type Options struct {
	// Document is the path of the document to generate bindings from.
	Document string
	// Target is the language to generate bindings for, eg: `go`.
	Target string
	// Out is the directory to write the bindings to. It is created if needed.
	Out string
	// Package is the Go package name. It defaults to Out's base name, lower cased, with every character other than a
	// letter or digit removed. Only the `go` target takes one.
	Package string
}

// PackageNameError is returned when a package name is given for a target other than `go`, which has no packages.
type PackageNameError struct {
	Target string
}

func (e *PackageNameError) Error() string {
	return fmt.Sprintf("a package name only applies to the go target, not %s", e.Target)
}

// Result is what generating bindings found worth reporting.
type Result struct {
	// Warnings, each with the JSON pointer it concerns, eg: a schema whose type is raw JSON.
	Warnings []Warning
}

// Generate writes the bindings of a document for a target into a directory. It writes nothing unless it succeeds, &
// then only writes its own, fixed, set of files, leaving any other file there alone. A document that fails to load
// gives the loader's *doupopenrpc.InvalidDocumentError.
func Generate(opts Options) (Result, error) {
	t, ok := targets[opts.Target]
	if !ok {
		return Result{}, &UnknownTargetError{Target: opts.Target}
	}
	if opts.Out == "" {
		return Result{}, errors.New("no output directory given")
	}
	var pkg string
	if opts.Target == "go" {
		var err error
		if pkg, err = packageName(opts.Package, opts.Out); err != nil {
			return Result{}, err
		}
	} else if opts.Package != "" {
		return Result{}, &PackageNameError{Target: opts.Target}
	}
	doc, err := doupopenrpc.Load(opts.Document)
	if err != nil {
		return Result{}, err
	}
	if err := checkProtocol(doc, opts.Target, t); err != nil {
		return Result{}, err
	}
	source, err := relativeSource(opts.Document, opts.Out)
	if err != nil {
		return Result{}, err
	}

	m := buildModel(doc, t.validField)
	files, err := t.emit(m, emitOptions{pkg: pkg, source: source})
	if err != nil {
		return Result{}, fmt.Errorf("generate %s bindings for %s: %w", opts.Target, opts.Document, err)
	}

	// Only now that every file is generated is anything written.
	if err := os.MkdirAll(opts.Out, 0o755); err != nil {
		return Result{}, err
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(opts.Out, f.name), f.data, 0o644); err != nil {
			return Result{}, err
		}
	}
	return Result{Warnings: m.Warnings}, nil
}

// relativeSource is the document's path relative to the output directory, with `/` separators, as generated files
// name it.
func relativeSource(document, out string) (string, error) {
	absDoc, err := filepath.Abs(document)
	if err != nil {
		return "", err
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absOut, absDoc)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}
