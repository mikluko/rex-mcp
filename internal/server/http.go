package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const (
	metadataPath   = "/.well-known/oauth-protected-resource"
	sessionTimeout = time.Hour
)

// HTTPOptions configures access over HTTP. Every field is required.
type HTTPOptions struct {
	// Resource is the URL clients connect to, and the audience their access
	// tokens must name.
	Resource string
	// Issuer is the OpenID Connect provider that issues those tokens.
	Issuer string
	// Subjects are the sub claims let in. The issuer's other users are
	// refused: a valid token says who someone is, not that they may have a
	// shell here.
	Subjects []string
}

func (o HTTPOptions) validate() (*url.URL, error) {
	resource, err := secureURL(o.Resource)
	if err != nil {
		return nil, fmt.Errorf("resource: %w", err)
	}
	if _, err := secureURL(o.Issuer); err != nil {
		return nil, fmt.Errorf("issuer: %w", err)
	}
	if len(o.Subjects) == 0 || slices.Contains(o.Subjects, "") {
		return nil, errors.New("no subject is allowed in")
	}
	return resource, nil
}

// HTTPHandler serves MCP clients at the path of the resource URL, and the
// metadata that tells them where to sign in. ctx bounds the life of the
// handler, not only the fetch of the issuer's configuration.
func (s *Server) HTTPHandler(ctx context.Context, opts HTTPOptions) (http.Handler, error) {
	resource, err := opts.validate()
	if err != nil {
		return nil, err
	}
	provider, err := oidc.NewProvider(ctx, opts.Issuer)
	if err != nil {
		return nil, fmt.Errorf("read issuer configuration: %w", err)
	}
	path := resource.EscapedPath()
	if path == "" {
		path = "/"
	}
	metadata := *resource
	metadata.Path, metadata.RawPath = metadataPath, ""
	if path != "/" {
		metadata = *metadata.JoinPath(path)
	}

	authenticate := auth.RequireBearerToken(
		verifier(provider.VerifierContext(ctx, &oidc.Config{ClientID: opts.Resource})),
		&auth.RequireBearerTokenOptions{ResourceMetadataURL: metadata.String()},
	)
	clients := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return s.mcp },
		&mcp.StreamableHTTPOptions{
			SessionTimeout: sessionTimeout,
			// The check refuses a reverse proxy on this host, and guards
			// servers that trust whoever reaches them. This one asks for a
			// token.
			DisableLocalhostProtection: true,
		},
	)
	mux := http.NewServeMux()
	mux.Handle(exactly(path), authenticate(allowSubjects(opts.Subjects, clients)))
	mux.Handle(exactly(metadata.EscapedPath()), auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               opts.Resource,
		AuthorizationServers:   []string{opts.Issuer},
		ScopesSupported:        []string{oidc.ScopeOpenID},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "Rex",
	}))
	return mux, nil
}

// exactly is the ServeMux pattern of one path, without the paths below it.
func exactly(path string) string {
	if path[len(path)-1] == '/' {
		return path + "{$}"
	}
	return path
}

func secureURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Host == "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (u.Scheme != "http" || !loopback)) {
		return nil, fmt.Errorf("%q is not a plain https:// URL", raw)
	}
	return u, nil
}

func verifier(v *oidc.IDTokenVerifier) auth.TokenVerifier {
	return func(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
		token, err := v.Verify(ctx, raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", auth.ErrInvalidToken, err)
		}
		return &auth.TokenInfo{UserID: token.Subject, Expiration: token.Expiry}, nil
	}
}

func allowSubjects(subjects []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := auth.TokenInfoFromContext(r.Context())
		if info == nil || !slices.Contains(subjects, info.UserID) {
			if info != nil {
				slog.WarnContext(r.Context(), "refused a user of the issuer", "subject", info.UserID)
			}
			http.Error(w, "this user is not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
