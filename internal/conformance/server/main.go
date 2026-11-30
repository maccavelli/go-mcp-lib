// Command server runs the conformance fixture for the official MCP runner's
// server leg. It listens on a loopback address, prints one line
// "url=http://HOST:PORT/mcp" once it accepts connections, and serves until
// SIGINT or SIGTERM.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/conformance/fixture"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.Interrupt, syscall.SIGTERM))
}

// run serves until ctx ends or one of signals (at least one) arrives; it
// returns 2 for a usage error and 1 for any other failure.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, signals ...os.Signal) int {
	flags := flag.NewFlagSet("conformance-server", flag.ContinueOnError)
	flags.SetOutput(stderr)
	address := flags.String("addr", "127.0.0.1:0", "loopback listen address")
	if err := flags.Parse(args); err != nil || len(signals) == 0 {
		return 2
	}
	ctx, stop := signal.NotifyContext(ctx, signals...)
	defer stop()
	if err := serve(ctx, *address, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "conformance-server:", err)
		return 1
	}
	return 0
}

func serve(ctx context.Context, address string, stdout io.Writer) error {
	server, handler, err := fixture.New()
	if err != nil {
		return err
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return err
	}
	httpServer := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- httpServer.Serve(listener) }()
	if _, err = fmt.Fprintf(stdout, "url=http://%s/mcp\n", listener.Addr()); err != nil {
		return errors.Join(err, httpServer.Close())
	}
	select {
	case err = <-served:
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = errors.Join(httpServer.Shutdown(shutdown), server.Shutdown(shutdown))
		cancel()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
