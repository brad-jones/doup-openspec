//go:build missinghandler

// Command missinghandler is a component that doesn't implement every export, so it must not build. It is only built,
// with `-tags missinghandler`, by TestMissingHandler.
package main

import (
	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
)

// ecosystem has no DiscoverDeps.
type ecosystem struct{}

func main() {
	conn := plugin.NewComponent(doupjsonrpc.Stdio(), func(plugin.Imports) plugin.Exports {
		return &ecosystem{}
	})
	<-conn.Done()
}
