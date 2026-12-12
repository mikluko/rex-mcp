// Command rex-mcp serves a Rex server's control API to an MCP client over
// standard input and output.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
	"sarak.sh/mikluko/rex-mcp/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "rex-mcp:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("rex-mcp", flag.ContinueOnError)
	addr := flags.String("server", os.Getenv("REX_SERVER"), "Rex server `address`: unix://, http:// or https:// (default $REX_SERVER, else this machine's server as the rex CLI finds it)")
	access := flags.String("access", "drive", "what the tools may do: `level` read-only, drive or admin")
	version := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *version {
		fmt.Println(buildVersion())
		return nil
	}
	level, err := parseAccess(*access)
	if err != nil {
		return err
	}
	endpoint, err := findEndpoint(ctx, *addr)
	if err != nil {
		return err
	}
	srv, err := server.New(ctx, endpoint, server.Options{
		Access:   level,
		Version:  buildVersion(),
		OwnBlock: os.Getenv("REX_BLOCK"),
	})
	if err != nil {
		return err
	}
	defer srv.Close()
	return srv.Run(ctx, &mcp.StdioTransport{})
}

func parseAccess(level string) (server.Access, error) {
	switch level {
	case "read-only":
		return server.ReadOnly, nil
	case "drive":
		return server.Drive, nil
	case "admin":
		return server.Admin, nil
	}
	return 0, fmt.Errorf("unknown access level %q: want read-only, drive or admin", level)
}

func findEndpoint(ctx context.Context, addr string) (rex.Endpoint, error) {
	if addr == "" {
		return rex.LocalEndpoint(ctx)
	}
	return rex.ParseEndpoint(addr)
}

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return cmp.Or(info.Main.Version, "unknown")
}
