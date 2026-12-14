// The doup_proxy executable serves the proxy's management interface on its stdin & stdout. See ../README.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
)

func main() {
	cacheDir := flag.String("cache-dir", "/cache", "where the response cache is kept")
	port := flag.Uint("port", uint(doupproxy.DefaultPort), "the port the proxy listens on, on every address")
	flag.Parse()
	if *port == 0 || *port > 65535 {
		fmt.Fprintf(os.Stderr, "doup_proxy: --port must be from 1 to 65535, not %d\n", *port)
		os.Exit(2)
	}

	proxy, err := doupproxy.New(doupproxy.Options{CacheDir: *cacheDir, Port: uint16(*port)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "doup_proxy: %v\n", err)
		os.Exit(1)
	}

	// SIGINT & SIGTERM end the connection, so the proxy stops as if the host had gone.
	stdio := doupjsonrpc.Stdio()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, func() { _ = stdio.Close() })

	if err := proxy.Serve(stdio); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "doup_proxy: %v\n", err)
		os.Exit(1)
	}
}
