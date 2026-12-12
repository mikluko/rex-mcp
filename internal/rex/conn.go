package rex

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	subprotocol  = "rex.control.v1"
	pingInterval = 30 * time.Second
	pingTimeout  = 10 * time.Second
)

// Error is a server's refusal of one call. The connection stays usable.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Conn is a control connection that may use every session on the server. It is
// safe for concurrent use.
type Conn struct {
	ws       *websocket.Conn
	maxBytes int
	done     chan struct{}

	mu      sync.Mutex
	nextID  uint64
	pending map[string]chan message
	err     error
}

type message struct {
	Type     string         `json:"type"`
	ID       string         `json:"id,omitzero"`
	Method   string         `json:"method,omitzero"`
	Payload  jsontext.Value `json:"payload,omitzero"`
	Error    *Error         `json:"error,omitzero"`
	Protocol string         `json:"protocol,omitzero"`
	Limits   struct {
		MaxMessageBytes int `json:"max_message_bytes"`
	} `json:"limits,omitzero"`
}

type hello struct {
	Type        string     `json:"type"`
	APIRevision int        `json:"api_revision"`
	Client      clientInfo `json:"client"`
}

type clientInfo struct {
	Kind     string `json:"kind"`
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Version  string `json:"version"`
}

// anyRevision claims every API revision, which makes the server use its newest:
// the one its catalog describes, and the one callers therefore write for.
const anyRevision = math.MaxInt32

// Dial opens a control connection, naming the program to the server as name and
// version. ctx bounds the handshake only.
func (e Endpoint) Dial(ctx context.Context, name, version string) (*Conn, error) {
	ws, _, err := websocket.Dial(ctx, e.base+"/api/control", &websocket.DialOptions{
		HTTPClient:   e.client,
		Subprotocols: []string{subprotocol},
	})
	if err != nil {
		return nil, fmt.Errorf("connect to rex server: %w", err)
	}
	ws.SetReadLimit(-1)
	welcome, err := handshake(ctx, ws, name, version)
	if err != nil {
		_ = ws.CloseNow()
		return nil, fmt.Errorf("rex handshake: %w", err)
	}
	c := &Conn{
		ws:       ws,
		maxBytes: welcome.Limits.MaxMessageBytes,
		done:     make(chan struct{}),
		pending:  map[string]chan message{},
	}
	go c.read()
	go c.keepAlive()
	if _, err := c.Call(ctx, "session.attach_all", jsontext.Value(`{"event_scope":"session"}`)); err != nil {
		c.Close()
		return nil, fmt.Errorf("attach to sessions: %w", err)
	}
	return c, nil
}

func handshake(ctx context.Context, ws *websocket.Conn, name, version string) (message, error) {
	platform := runtime.GOOS
	if platform == "darwin" {
		platform = "macos"
	}
	h, err := json.Marshal(hello{
		Type:        "hello",
		APIRevision: anyRevision,
		Client:      clientInfo{Kind: "agent", Platform: platform, Name: name, Version: version},
	})
	if err != nil {
		return message{}, err
	}
	if err := ws.Write(ctx, websocket.MessageText, h); err != nil {
		return message{}, err
	}
	_, data, err := ws.Read(ctx)
	if err != nil {
		return message{}, err
	}
	var m message
	if err := json.Unmarshal(data, &m); err != nil {
		return message{}, err
	}
	if m.Type != "welcome" || m.Protocol != subprotocol {
		return message{}, fmt.Errorf("unexpected first message %q, protocol %q", m.Type, m.Protocol)
	}
	return m, nil
}

// Call runs a method and returns its result. The server's refusal is an *Error.
// After any other error the server may have run the method anyway.
func (c *Conn) Call(ctx context.Context, method string, payload jsontext.Value) (jsontext.Value, error) {
	id, reply, err := c.register()
	if err != nil {
		return nil, err
	}
	defer c.forget(id)

	data, err := json.Marshal(message{Type: "request", ID: id, Method: method, Payload: payload})
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", method, err)
	}
	if len(data) > c.maxBytes {
		return nil, &Error{
			Code:    "too_large",
			Message: fmt.Sprintf("the request is %d bytes and the server accepts %d", len(data), c.maxBytes),
			Status:  413,
		}
	}
	// A write cut short by its context closes the connection, so the caller's
	// cancellation is kept away from it.
	if err := c.write(context.WithoutCancel(ctx), data); err != nil {
		return nil, fmt.Errorf("send %s: %w", method, err)
	}
	select {
	case m := <-reply:
		if m.Error != nil {
			return nil, m.Error
		}
		return m.Payload, nil
	case <-c.done:
		return nil, fmt.Errorf("%s: connection lost before the answer: %w", method, c.cause())
	case <-ctx.Done():
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

func (c *Conn) write(ctx context.Context, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	return c.ws.Write(ctx, websocket.MessageText, data)
}

// Done is closed once the connection is lost.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close ends the connection and fails the calls still waiting on it.
func (c *Conn) Close() { _ = c.ws.Close(websocket.StatusNormalClosure, "") }

func (c *Conn) register() (string, chan message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return "", nil, fmt.Errorf("connection lost: %w", c.err)
	}
	c.nextID++
	id := strconv.FormatUint(c.nextID, 10)
	reply := make(chan message, 1)
	c.pending[id] = reply
	return id, reply, nil
}

func (c *Conn) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, id)
}

func (c *Conn) cause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) read() {
	for {
		_, data, err := c.ws.Read(context.Background())
		if err != nil {
			c.fail(err)
			return
		}
		var m message
		if err := json.Unmarshal(data, &m); err != nil {
			_ = c.ws.CloseNow()
			c.fail(fmt.Errorf("unreadable message: %w", err))
			return
		}
		if m.Type == "response" {
			c.deliver(m)
		}
	}
}

func (c *Conn) deliver(m message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if reply, ok := c.pending[m.ID]; ok {
		delete(c.pending, m.ID)
		reply <- m
	}
}

func (c *Conn) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = errors.Join(c.err, err)
	close(c.done)
}

func (c *Conn) keepAlive() {
	tick := time.NewTicker(pingInterval)
	defer tick.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-tick.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
		err := c.ws.Ping(ctx)
		cancel()
		if err != nil {
			_ = c.ws.CloseNow()
			return
		}
	}
}
