// Command fakedoup stands in for doup in the install tests: it prints `doup version <version>` for `--version`, as
// doup does, & the running executable as doup_selfupdate resolves it for `--executable`. Build it with
// `-ldflags "-X main.version=<version>"`.
package main

import (
	"fmt"
	"os"

	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

var version = "0.0.0-dev"

func main() {
	if len(os.Args) < 2 {
		return
	}
	switch os.Args[1] {
	case "--version":
		fmt.Println("doup version " + version)
	case "--executable":
		exe, err := doupselfupdate.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(exe)
	default:
		fmt.Fprintln(os.Stderr, "unknown argument "+os.Args[1])
		os.Exit(1)
	}
}
