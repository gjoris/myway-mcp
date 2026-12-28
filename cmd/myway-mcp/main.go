// Command myway-mcp serves read-only MyWay.be used-car data over MCP (stdio).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gjoris/myway-mcp/internal/mcpserver"
	"github.com/gjoris/myway-mcp/internal/myway"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	c := myway.NewClient()
	if lang := os.Getenv("MYWAY_LANG"); lang == "nl" || lang == "fr" {
		c.Language = lang
	}
	if v := os.Getenv("MYWAY_MIN_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return fmt.Errorf("MYWAY_MIN_INTERVAL must be a duration of at least 1s, got %q", v)
		}
		c.MinInterval = d
	}
	if v := os.Getenv("MYWAY_CACHE_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("MYWAY_CACHE_TTL: %w", err)
		}
		c.CacheTTL = d
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return mcpserver.New(&myway.Service{C: c}).Run(ctx, &mcp.StdioTransport{})
}
