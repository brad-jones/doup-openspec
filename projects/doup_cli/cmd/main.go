// Command doup keeps the dependencies of repos up to date through pull requests. See README.md.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// version is doup's version, set when building with `-ldflags "-X main.version=..."`.
var version = "0.0.0-dev"

func main() {
	ctx, stop := notifyContext(context.Background())
	defer stop()
	os.Exit(newApp(os.Stdout, os.Stderr, os.Environ()).execute(ctx, os.Args[1:]))
}

// notifyContext is cancelled by the first interrupt or termination signal. It then stops listening, so a second signal
// gets Go's default behaviour & ends the process straight away, without waiting for the run to clean up.
func notifyContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop()
	}()
	return ctx, stop
}
