package rex_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
	"sarak.sh/mikluko/rex-mcp/internal/rex/rextest"
)

func dial(t *testing.T, s *rextest.Server) *rex.Conn {
	t.Helper()
	c, err := s.Endpoint().Dial(t.Context(), "test", "1.2.3")
	require.NoError(t, err)
	t.Cleanup(c.Close)
	return c
}

func TestConn_HelloClaimsNewestRevision(t *testing.T) {
	s := rextest.New(t, "{}")
	dial(t, s)
	var hello struct {
		APIRevision int `json:"api_revision"`
		Client      struct {
			Kind, Name, Version string
		} `json:"client"`
	}
	require.NoError(t, json.Unmarshal(s.Hello(), &hello, json.MatchCaseInsensitiveNames(true)))
	require.Greater(t, hello.APIRevision, 1_000_000)
	require.Equal(t, "agent", hello.Client.Kind)
	require.Equal(t, "test", hello.Client.Name)
	require.Less(t, len(s.Hello()), 512)
}

func TestConn_ConcurrentCallsGetTheirOwnAnswers(t *testing.T) {
	s := rextest.New(t, "{}")
	s.Handle("echo", func(p jsontext.Value) (any, error) { return p, nil })
	c := dial(t, s)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			want, err := json.Marshal(i)
			if err != nil {
				t.Error(err)
				return
			}
			got, err := c.Call(t.Context(), "echo", want)
			if err != nil || string(got) != string(want) {
				t.Errorf("call %d: got %s, %v", i, got, err)
			}
		})
	}
	wg.Wait()
}

func TestConn_RefusalKeepsConnection(t *testing.T) {
	s := rextest.New(t, "{}")
	s.Handle("ok", func(jsontext.Value) (any, error) { return 1, nil })
	c := dial(t, s)
	_, err := c.Call(t.Context(), "absent", nil)
	re, ok := errors.AsType[*rex.Error](err)
	require.True(t, ok)
	require.Equal(t, "method_not_found", re.Code)

	_, err = c.Call(t.Context(), "ok", jsontext.Value(`"`+strings.Repeat("x", 70_000)+`"`))
	re, ok = errors.AsType[*rex.Error](err)
	require.True(t, ok)
	require.Equal(t, "too_large", re.Code)

	_, err = c.Call(t.Context(), "ok", nil)
	require.NoError(t, err)
}

func TestConn_LostConnectionFailsPendingCall(t *testing.T) {
	s := rextest.New(t, "{}")
	s.Handle("crash", func(jsontext.Value) (any, error) { return nil, errors.New("crash") })
	c := dial(t, s)
	_, err := c.Call(t.Context(), "crash", nil)
	require.ErrorContains(t, err, "connection lost before the answer")
	<-c.Done()
	_, err = c.Call(t.Context(), "crash", nil)
	require.ErrorContains(t, err, "connection lost")
}

func TestConn_CancelledCallKeepsConnection(t *testing.T) {
	s := rextest.New(t, "{}")
	release := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	s.Handle("slow", func(jsontext.Value) (any, error) { cancel(); <-release; return 1, nil })
	s.Handle("ok", func(jsontext.Value) (any, error) { return 1, nil })
	c := dial(t, s)
	_, err := c.Call(ctx, "slow", nil)
	require.ErrorIs(t, err, context.Canceled)
	close(release)
	_, err = c.Call(t.Context(), "ok", nil)
	require.NoError(t, err)
}

func TestParseEndpoint(t *testing.T) {
	for _, addr := range []string{"/run/rex.sock", "unix:///run/rex.sock", "http://box:7297", "https://box"} {
		_, err := rex.ParseEndpoint(addr)
		require.NoError(t, err, addr)
	}
	for _, addr := range []string{"", "studio", "ssh://box", "box:7297", "unix://rel/path"} {
		_, err := rex.ParseEndpoint(addr)
		require.Error(t, err, addr)
	}
}
