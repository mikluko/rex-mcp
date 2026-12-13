// Command rex-mcp serves a Rex server's control API to MCP clients, over
// standard input and output or over HTTP.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
	"sarak.sh/mikluko/rex-mcp/internal/server"
)

const shutdownTimeout = 5 * time.Second

type config struct {
	addr    string
	access  string
	listen  string
	http    server.HTTPOptions
	version bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "rex-mcp:", err)
		os.Exit(1)
	}
}

func parseFlags(args []string) (config, error) {
	var c config
	flags := flag.NewFlagSet("rex-mcp", flag.ContinueOnError)
	flags.StringVar(&c.addr, "server", os.Getenv("REX_SERVER"), "Rex server `address`: unix://, http:// or https:// (default $REX_SERVER, else this machine's server as the rex CLI finds it)")
	flags.StringVar(&c.access, "access", "drive", "what the tools may do: `level` read-only, drive or admin")
	flags.StringVar(&c.listen, "listen", "", "serve HTTP on `host:port` instead of standard input and output; needs -resource, -issuer and -allow-subject")
	flags.StringVar(&c.http.Resource, "resource", "", "with -listen, the `URL` clients connect to and their tokens name as audience")
	flags.StringVar(&c.http.Issuer, "issuer", "", "with -listen, the `URL` of the OpenID Connect provider that issues the tokens")
	flags.Func("allow-subject", "with -listen, the `sub` claim of a user to let in (repeatable)", func(sub string) error {
		c.http.Subjects = append(c.http.Subjects, sub)
		return nil
	})
	flags.BoolVar(&c.version, "version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if flags.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if c.listen == "" && (c.http.Resource != "" || c.http.Issuer != "" || len(c.http.Subjects) > 0) {
		return config{}, errors.New("-resource, -issuer and -allow-subject need -listen")
	}
	return c, nil
}

func run(ctx context.Context, args []string) error {
	c, err := parseFlags(args)
	if err != nil {
		return err
	}
	if c.version {
		fmt.Println(buildVersion())
		return nil
	}
	level, err := parseAccess(c.access)
	if err != nil {
		return err
	}
	endpoint, err := findEndpoint(ctx, c.addr)
	if err != nil {
		return err
	}
	opts := server.Options{Access: level, Version: buildVersion()}
	if c.listen == "" {
		opts.OwnBlock = os.Getenv("REX_BLOCK")
	}
	srv, err := server.New(ctx, endpoint, opts)
	if err != nil {
		return err
	}
	defer srv.Close()
	if c.listen == "" {
		return srv.Run(ctx, &mcp.StdioTransport{})
	}
	handler, err := srv.HTTPHandler(ctx, c.http)
	if err != nil {
		return err
	}
	return serve(ctx, c.listen, handler)
}

func serve(ctx context.Context, addr string, handler http.Handler) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	fmt.Fprintln(os.Stderr, "rex-mcp: listening on", listener.Addr())
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// A client's event stream outlives any grace period, so what is still open
	// after it is cut.
	grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(grace); err != nil {
		return srv.Close()
	}
	return nil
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

// version is set by the Nix build, whose build info names no module version.
var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return cmp.Or(info.Main.Version, "unknown")
}
