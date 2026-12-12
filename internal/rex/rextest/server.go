package rextest

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
)

// Handler answers one method call. An error other than a *rex.Error drops the
// connection without an answer.
type Handler func(payload jsontext.Value) (any, error)

// Server answers the control API from a catalog and a set of handlers. It
// answers session.attach_all by itself, and refuses a method with no handler.
type Server struct {
	// Address is what rex.ParseEndpoint takes.
	Address string

	t  *testing.T
	mu sync.Mutex

	catalog  string
	handlers map[string]Handler
	hello    jsontext.Value
	conns    []*websocket.Conn
}

// New starts a server that stops with the test.
func New(t *testing.T, catalog string) *Server {
	t.Helper()
	s := &Server{t: t, catalog: catalog, handlers: map[string]Handler{
		"session.attach_all": func(jsontext.Value) (any, error) { return map[string]any{}, nil },
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/help", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		_, _ = w.Write([]byte(s.catalog))
	})
	mux.HandleFunc("GET /api/control", s.control)
	srv := httptest.NewServer(mux)
	t.Cleanup(func() {
		s.Drop()
		srv.Close()
	})
	s.Address = srv.URL
	return s
}

// Handle sets the answer to a method.
func (s *Server) Handle(method string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[method] = h
}

// SetCatalog replaces the catalog served from then on.
func (s *Server) SetCatalog(catalog string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalog = catalog
}

// Hello returns the last hello a client sent.
func (s *Server) Hello() jsontext.Value {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hello
}

// Drop cuts every open control connection.
func (s *Server) Drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.CloseNow()
	}
	s.conns = nil
}

func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"rex.control.v1"}})
	if err != nil {
		return
	}
	defer func() { _ = ws.CloseNow() }()
	_, hello, err := ws.Read(r.Context())
	if err != nil {
		return
	}
	s.mu.Lock()
	s.hello = hello
	s.conns = append(s.conns, ws)
	s.mu.Unlock()
	s.send(r.Context(), ws, `{"type":"welcome","protocol":"rex.control.v1","limits":{"max_message_bytes":65536}}`)
	s.send(r.Context(), ws, `{"type":"event","seq":1,"payload":{"type":"unheard_of"}}`)
	for {
		_, data, err := ws.Read(r.Context())
		if err != nil {
			return
		}
		go s.answer(r.Context(), ws, data)
	}
}

func (s *Server) answer(ctx context.Context, ws *websocket.Conn, data []byte) {
	var req struct {
		ID      string         `json:"id"`
		Method  string         `json:"method"`
		Payload jsontext.Value `json:"payload"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		_ = ws.CloseNow()
		return
	}
	s.mu.Lock()
	h := s.handlers[req.Method]
	s.mu.Unlock()
	if h == nil {
		h = func(jsontext.Value) (any, error) {
			return nil, &rex.Error{Code: "method_not_found", Message: req.Method, Status: 404}
		}
	}
	reply := map[string]any{"type": "response", "id": req.ID, "seq": 1}
	result, err := h(req.Payload)
	switch err := err.(type) {
	case nil:
		reply["payload"] = result
	case *rex.Error:
		reply["error"] = err
	default:
		_ = ws.CloseNow()
		return
	}
	out, err := json.Marshal(reply)
	if err != nil {
		_ = ws.CloseNow()
		return
	}
	s.send(ctx, ws, string(out))
}

func (s *Server) send(ctx context.Context, ws *websocket.Conn, text string) {
	_ = ws.Write(ctx, websocket.MessageText, []byte(text))
}

// Endpoint is the server's parsed address.
func (s *Server) Endpoint() rex.Endpoint {
	s.t.Helper()
	e, err := rex.ParseEndpoint(s.Address)
	require.NoError(s.t, err)
	return e
}
