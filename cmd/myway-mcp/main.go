// Command myway-mcp serves read-only MyWay.be used-car data over MCP (stdio).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gjoris/myway-mcp/internal/mcpserver"
	"github.com/gjoris/myway-mcp/internal/myway"
)

// Process hooks, replaced in tests.
var (
	exit             = os.Exit
	getenv           = os.Getenv
	stdin  io.Reader = os.Stdin
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
)

func main() {
	exit(run(context.Background(), getenv, stdin, stdout, stderr))
}

// run serves MCP over in/out until the client disconnects or ctx ends.
// Exit codes: 0 normal end, 1 transport error, 2 invalid settings.
func run(ctx context.Context, getenv func(string) string, in io.Reader, out, errOut io.Writer) int {
	c, err := newClient(getenv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	t := &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}}
	err = mcpserver.New(&myway.Service{C: c}).Run(ctx, t)
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
		return 0
	}
	fmt.Fprintln(errOut, err)
	return 1
}

// newClient builds the API client from MYWAY_* environment settings.
func newClient(getenv func(string) string) (*myway.Client, error) {
	c := myway.NewClient()
	switch lang := getenv("MYWAY_LANG"); lang {
	case "":
	case "nl", "fr":
		c.Language = lang
	default:
		return nil, fmt.Errorf("MYWAY_LANG must be nl or fr, got %q", lang)
	}
	if v := getenv("MYWAY_MIN_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return nil, fmt.Errorf("MYWAY_MIN_INTERVAL must be a duration of at least 1s, got %q", v)
		}
		c.MinInterval = d
	}
	if v := getenv("MYWAY_CACHE_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("MYWAY_CACHE_TTL: %w", err)
		}
		c.CacheTTL = d
	}
	return c, nil
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
