// Command doup_bindgen generates bindings for both sides of an interface from an extended OpenRPC document. See
// README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	doupbindgen "github.com/brad-jones/doup-openspec/projects/doup_bindgen"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run runs the command, returning its exit status: 0 when the bindings were written, 1 when the document or generation
// failed, & 2 when it was invoked wrongly.
func run(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("doup_bindgen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", "", "the language to generate bindings for: "+strings.Join(doupbindgen.Targets(), ", "))
	out := fs.String("out", "", "the directory to write the bindings to, created if needed")
	pkg := fs.String("package", "", "the Go package name, for the go target only (default: the output directory's "+
		"name, lower cased, with every character other than a letter or digit removed)")
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: doup_bindgen --target <target> --out <dir> [--package <name>] <document>")
		_, _ = fmt.Fprintln(stderr)
		_, _ = fmt.Fprintln(stderr, "Generates bindings for both sides of the interface an extended OpenRPC document "+
			"describes.")
		_, _ = fmt.Fprintln(stderr)
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	usageError := func(msg string) int {
		_, _ = fmt.Fprintln(stderr, "doup_bindgen: "+msg)
		fs.Usage()
		return 2
	}
	switch {
	case fs.NArg() != 1:
		return usageError("give exactly one document")
	case *target == "":
		return usageError("--target is required")
	case *out == "":
		return usageError("--out is required")
	case *pkg != "" && *target != "go" && slices.Contains(doupbindgen.Targets(), *target):
		// An unknown target is reported as such, listing the targets, by Generate.
		return usageError("--package only applies to the go target")
	}

	result, err := doupbindgen.Generate(doupbindgen.Options{
		Document: fs.Arg(0), Target: *target, Out: *out, Package: *pkg,
	})
	for _, w := range result.Warnings {
		_, _ = fmt.Fprintf(stderr, "doup_bindgen: warning: %s\n", w)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "doup_bindgen: %v\n", err)
		return 1
	}
	return 0
}
