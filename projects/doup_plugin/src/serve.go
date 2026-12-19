package src

import (
	"errors"
	"io"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/ecosystem"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/notes"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/platform"
)

// ServeEcosystem serves an ecosystem plugin on the process's standard input & output until its standard input closes,
// then returns nil, or the connection's error when it ended any other way. The plugin's exports are the ones
// newExports returns, which may call the host through the imports it is given.
func ServeEcosystem(newExports func(ecosystem.Imports) ecosystem.Exports) error {
	return serveEcosystem(doupjsonrpc.Stdio(), newExports)
}

// ServePlatform serves a platform plugin, as ServeEcosystem does an ecosystem plugin.
func ServePlatform(newExports func(platform.Imports) platform.Exports) error {
	return servePlatform(doupjsonrpc.Stdio(), newExports)
}

// ServeNotes serves a notes plugin, as ServeEcosystem does an ecosystem plugin.
func ServeNotes(newExports func(notes.Imports) notes.Exports) error {
	return serveNotes(doupjsonrpc.Stdio(), newExports)
}

func serveEcosystem(stream io.ReadWriteCloser, newExports func(ecosystem.Imports) ecosystem.Exports) error {
	return wait(ecosystem.NewComponent(stream, newExports))
}

func servePlatform(stream io.ReadWriteCloser, newExports func(platform.Imports) platform.Exports) error {
	return wait(platform.NewComponent(stream, newExports))
}

func serveNotes(stream io.ReadWriteCloser, newExports func(notes.Imports) notes.Exports) error {
	return wait(notes.NewComponent(stream, newExports))
}

// wait waits for conn to end, which is a success when the host closed its end.
func wait(conn *doupjsonrpc.Conn) error {
	<-conn.Done()
	if err := conn.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
