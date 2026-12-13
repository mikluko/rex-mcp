package server

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"sarak.sh/mikluko/rex-mcp/internal/rex/rextest"
)

const resource = "https://rex.example.com/mcp"

type issuer struct {
	url string
	key *rsa.PrivateKey
}

func newIssuer(t *testing.T) issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	s := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: oidc.RS256}}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.SetIssuer(srv.URL)
	return issuer{url: srv.URL, key: key}
}

func (i issuer) token(iss, aud, sub string, life time.Duration) string {
	return oidctest.SignIDToken(i.key, "k", oidc.RS256,
		fmt.Sprintf(`{"iss":%q,"aud":[%q],"sub":%q,"exp":%d}`, iss, aud, sub, time.Now().Add(life).Unix()))
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func serveHTTP(t *testing.T, i issuer) *httptest.Server {
	t.Helper()
	r := rextest.New(t, catalog)
	r.Handle("session.list", func(jsontext.Value) (any, error) { return "listed", nil })
	s, err := New(t.Context(), r.Endpoint(), Options{Access: Drive})
	require.NoError(t, err)
	t.Cleanup(s.Close)
	h, err := s.HTTPHandler(t.Context(), HTTPOptions{Resource: resource, Issuer: i.url, Subjects: []string{"alice", "carol"}})
	require.NoError(t, err)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTP_AllowedSubjectCallsTools(t *testing.T) {
	i := newIssuer(t)
	srv := serveHTTP(t, i)
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearer(i.token(i.url, resource, "alice", time.Hour))},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	got, isErr := callTool(t, cs, "session_list", map[string]any{})
	require.False(t, isErr)
	require.Equal(t, `"listed"`, got)
}

func TestHTTP_Refusals(t *testing.T) {
	i, stranger := newIssuer(t), newIssuer(t)
	srv := serveHTTP(t, i)
	for name, tt := range map[string]struct {
		token string
		want  int
	}{
		"no token":         {"", http.StatusUnauthorized},
		"garbage":          {"garbage", http.StatusUnauthorized},
		"another audience": {i.token(i.url, "https://other.example.com", "alice", time.Hour), http.StatusUnauthorized},
		"expired":          {i.token(i.url, resource, "alice", -time.Hour), http.StatusUnauthorized},
		"another issuer":   {stranger.token(stranger.url, resource, "alice", time.Hour), http.StatusUnauthorized},
		"forged issuer":    {stranger.token(i.url, resource, "alice", time.Hour), http.StatusUnauthorized},
		"another subject":  {i.token(i.url, resource, "bob", time.Hour), http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/mcp",
				strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			require.NoError(t, err)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			resp, err := srv.Client().Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			require.Equal(t, tt.want, resp.StatusCode)
			if tt.want == http.StatusUnauthorized {
				require.Contains(t, resp.Header.Get("WWW-Authenticate"),
					`resource_metadata="https://rex.example.com/.well-known/oauth-protected-resource/mcp"`)
			}
		})
	}
}

func TestHTTP_MetadataNamesTheIssuer(t *testing.T) {
	i := newIssuer(t)
	srv := serveHTTP(t, i)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/.well-known/oauth-protected-resource/mcp", nil)
	require.NoError(t, err)
	resp, err := srv.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
	}
	require.NoError(t, json.UnmarshalRead(resp.Body, &got))
	require.Equal(t, resource, got.Resource)
	require.Equal(t, []string{i.url}, got.Servers)
}

func TestHTTPOptions(t *testing.T) {
	good := HTTPOptions{Resource: resource, Issuer: "https://id.example.com", Subjects: []string{"alice"}}
	_, err := good.validate()
	require.NoError(t, err)
	for name, spoil := range map[string]func(*HTTPOptions){
		"no resource":    func(o *HTTPOptions) { o.Resource = "" },
		"plain resource": func(o *HTTPOptions) { o.Resource = "http://rex.example.com" },
		"plain issuer":   func(o *HTTPOptions) { o.Issuer = "http://id.example.com" },
		"no subjects":    func(o *HTTPOptions) { o.Subjects = nil },
		"empty subject":  func(o *HTTPOptions) { o.Subjects = []string{""} },
	} {
		o := good
		spoil(&o)
		_, err := o.validate()
		require.Error(t, err, name)
	}
}

func initialize(t *testing.T, srv *httptest.Server, token, session string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`))
	require.NoError(t, err)
	req.Host = "rex.example.com"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	resp, err := srv.Client().Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestHTTP_ProxyOnTheSameHost(t *testing.T) {
	i := newIssuer(t)
	resp := initialize(t, serveHTTP(t, i), i.token(i.url, resource, "alice", time.Hour), "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTP_SessionBelongsToItsSubject(t *testing.T) {
	i := newIssuer(t)
	srv := serveHTTP(t, i)
	session := initialize(t, srv, i.token(i.url, resource, "alice", time.Hour), "").Header.Get("Mcp-Session-Id")
	require.NotEmpty(t, session)
	resp := initialize(t, srv, i.token(i.url, resource, "carol", time.Hour), session)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NotContains(t, string(body), "this user is not allowed")
}
