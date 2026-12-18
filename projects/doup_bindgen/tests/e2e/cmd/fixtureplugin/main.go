// Command fixtureplugin is a component serving the plugin example's interface over its own stdin & stdout, for the
// end to end tests. It writes diagnostics to stderr, which isn't part of the protocol.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
)

type ecosystem struct {
	host plugin.Imports
}

func (e *ecosystem) DiscoverDeps(ctx context.Context) (plugin.Dependencies, error) {
	_, _ = fmt.Fprintln(os.Stderr, "fixtureplugin: discovering dependencies")
	if err := e.host.HostLog(
		ctx,
		plugin.HostLogParams{Level: plugin.HostLogLevelInfo, Message: "discovering"},
	); err != nil {
		return nil, err
	}
	version, err := e.host.HostVersion(ctx)
	if err != nil {
		return nil, err
	}
	return plugin.Dependencies{{
		Name: "serde", CurrentVersion: "1.0.100", Registry: doupjsonrpc.Ptr("host " + version),
		Occurrences: []plugin.Occurrence{{ManifestPath: "Cargo.toml", CurrentVersion: "1.0.100"}},
	}}, nil
}

func main() {
	_, _ = fmt.Fprintln(os.Stderr, "fixtureplugin: starting")
	conn := plugin.NewComponent(doupjsonrpc.Stdio(), func(host plugin.Imports) plugin.Exports {
		return &ecosystem{host: host}
	})
	<-conn.Done()
	_, _ = fmt.Fprintln(os.Stderr, "fixtureplugin: the connection ended:", conn.Err())
}
