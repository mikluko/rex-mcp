package rex

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
)

// Endpoint is the address of one Rex server.
type Endpoint struct {
	base   string
	client *http.Client
}

// ParseEndpoint reads a unix:// URL, an absolute socket path, or an http:// or
// https:// URL. A Rex host label is an error: only the rex CLI resolves those.
func ParseEndpoint(addr string) (Endpoint, error) {
	if strings.HasPrefix(addr, "/") {
		addr = "unix://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil {
		return Endpoint{}, fmt.Errorf("parse server address: %w", err)
	}
	switch {
	case u.Scheme == "unix" && u.Host == "" && u.Path != "":
		return unixEndpoint(u.Path), nil
	case (u.Scheme == "http" || u.Scheme == "https") && u.Host != "":
		return Endpoint{base: u.Scheme + "://" + u.Host, client: &http.Client{}}, nil
	}
	return Endpoint{}, fmt.Errorf("server address %q is not a unix://, http:// or https:// address", addr)
}

func unixEndpoint(path string) Endpoint {
	var dialer net.Dialer
	return Endpoint{
		base: "http://localhost",
		client: &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", path)
			},
		}},
	}
}

// LocalEndpoint asks the rex CLI where this machine's server listens. The CLI
// starts the server when none is running.
func LocalEndpoint(ctx context.Context) (Endpoint, error) {
	out, err := exec.CommandContext(ctx, "rex", "whoami", "--json").Output()
	if err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return Endpoint{}, fmt.Errorf("rex whoami: %w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return Endpoint{}, fmt.Errorf("rex whoami: %w", err)
	}
	var who struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.Unmarshal(out, &who); err != nil {
		return Endpoint{}, fmt.Errorf("rex whoami: %w", err)
	}
	return ParseEndpoint(who.Endpoint)
}
