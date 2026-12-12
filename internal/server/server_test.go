package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
	"sarak.sh/mikluko/rex-mcp/internal/rex/rextest"
)

const catalog = `{
  "methods": [
    {"name": "session.list", "description": "List.", "input_schema": {"type": "object"}},
    {"name": "session.create", "description": "Create.", "input_schema": {"type": "object"},
     "request_example": "{\n  \"label\": \"x\"\n}", "validation_notes": ["Label it."]},
    {"name": "session.attach", "description": "Attach.", "input_schema": {"type": "object"}},
    {"name": "block.method", "description": "Call.", "input_schema": {"type": "object"}},
    {"name": "hosts.put", "description": "Put.", "input_schema": {"type": "object"}},
    {"name": "server.stop", "description": "Stop.", "input_schema": {"type": "object"}, "local": true},
    {"name": "session.brand_new", "description": "New.", "input_schema": {"type": "object"}}
  ],
  "block_types": [{"creator": "com.superlogical.terminal", "methods": [
    {"name": "format", "description": "Format.", "invoke": {"method": "com.superlogical.terminal.format"},
     "args_schema": {"type": "object"}},
    {"name": "blob_read", "description": "Blob.", "invoke": {"method": "com.superlogical.terminal.blob_read"},
     "args_schema": {"type": "object"}},
    {"name": "write", "description": "Write.", "invoke": {"method": "com.superlogical.terminal.write"},
     "args_schema": {"type": "object", "required": ["data"]}}
  ]}]
}`

func connect(t *testing.T, r *rextest.Server, access Access) *mcp.ClientSession {
	t.Helper()
	s, err := New(t.Context(), r.Endpoint(), Options{Access: access, OwnBlock: "block:own"})
	require.NoError(t, err)
	t.Cleanup(s.Close)
	here, there := mcp.NewInMemoryTransports()
	_, err = s.mcp.Connect(t.Context(), there, nil)
	require.NoError(t, err)
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	cs, err := client.Connect(t.Context(), here, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func toolNames(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	var names []string
	for tool, err := range cs.Tools(t.Context(), nil) {
		require.NoError(t, err)
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestAccess(t *testing.T) {
	reading := []string{"session_list", "terminal_blob_read", "terminal_capture", "terminal_format"}
	driving := append([]string{"session_brand_new", "session_create", "terminal_write"}, reading...)
	admin := append([]string{"hosts_put", "server_stop"}, driving...)
	for access, want := range map[Access][]string{ReadOnly: reading, Drive: driving, Admin: admin} {
		slices.Sort(want)
		require.Equal(t, want, toolNames(t, connect(t, rextest.New(t, catalog), access)))
	}
}

func TestCallPassesArgumentsThrough(t *testing.T) {
	r := rextest.New(t, catalog)
	r.Handle("com.superlogical.terminal.write", func(p jsontext.Value) (any, error) { return p, nil })
	args := map[string]any{"session_id": "s", "block_id": "b", "args": map[string]any{"data": "ls\r"}}
	got, isErr := callTool(t, connect(t, r, Drive), "terminal_write", args)
	require.False(t, isErr)
	require.JSONEq(t, `{"session_id":"s","block_id":"b","args":{"data":"ls\r"}}`, got)
}

func TestBadRequestCarriesTheMethodsRules(t *testing.T) {
	r := rextest.New(t, catalog)
	code := "bad_request"
	r.Handle("session.create", func(jsontext.Value) (any, error) {
		return nil, &rex.Error{Code: code, Message: "no", Status: 400}
	})
	cs := connect(t, r, Drive)
	got, isErr := callTool(t, cs, "session_create", map[string]any{})
	require.True(t, isErr)
	require.Equal(t, "bad_request: no\n\nRules of this method:\n- Label it.", got)

	code = "conflict"
	got, _ = callTool(t, cs, "session_create", map[string]any{})
	require.Equal(t, "conflict: no", got)
}

func TestReconnectTakesTheNewServersTools(t *testing.T) {
	r := rextest.New(t, catalog)
	r.Handle("session.list", func(jsontext.Value) (any, error) { return "listed", nil })
	s, err := New(t.Context(), r.Endpoint(), Options{Access: Drive})
	require.NoError(t, err)
	t.Cleanup(s.Close)

	first := s.conn
	r.SetCatalog(`{"methods": [{"name": "session.list", "input_schema": {"type": "object"}}]}`)
	r.Drop()
	<-first.Done()

	got, err := s.call(t.Context(), "session.list", nil)
	require.NoError(t, err)
	require.Equal(t, `"listed"`, string(got))
	require.Equal(t, map[string]bool{"session_list": true}, s.tools)
}

func TestBindings(t *testing.T) {
	var c rex.Catalog
	require.NoError(t, json.Unmarshal([]byte(catalog), &c))
	terminal := c.BlockTypes[0]
	terminal.Creator = "org.example.terminal"
	terminal.Methods = slices.Clone(terminal.Methods[2:])
	terminal.Methods[0].Invoke.Method = "org.example.terminal.write"
	c.BlockTypes = append(c.BlockTypes, terminal)

	bound, err := bindings(&c, Drive)
	require.NoError(t, err)
	byName := map[string]binding{}
	for _, b := range bound {
		byName[b.tool.Name] = b
	}
	require.Equal(t, "com.superlogical.terminal.write", byName["com_superlogical_terminal_write"].method)
	require.Equal(t, "org.example.terminal.write", byName["org_example_terminal_write"].method)
	require.NotContains(t, byName, "terminal_write")

	require.Equal(t, "Create.\n\nExample arguments: {\"label\":\"x\"}", byName["session_create"].tool.Description)
	require.True(t, byName["session_list"].tool.Annotations.ReadOnlyHint)
	require.False(t, byName["session_brand_new"].tool.Annotations.ReadOnlyHint)

	schema := fmt.Sprintf("%s", byName["com_superlogical_terminal_write"].tool.InputSchema)
	require.Contains(t, schema, `"required":["session_id","block_id","args"]`)
	schema = fmt.Sprintf("%s", byName["terminal_format"].tool.InputSchema)
	require.Contains(t, schema, `"required":["session_id","block_id"]`)
}

func TestCapture(t *testing.T) {
	r := rextest.New(t, catalog)
	r.Handle(formatMethod, func(jsontext.Value) (any, error) {
		return map[string]any{"content": "one\ntwo\n\nthree\n\n  \n", "eof": true}, nil
	})
	args := map[string]any{"session_id": "s", "block_id": "b", "lines": 3}
	got, isErr := callTool(t, connect(t, r, ReadOnly), "terminal_capture", args)
	require.False(t, isErr)
	require.Equal(t, "two\n\nthree", got)
}

func TestCapture_LongOutputReadsOnlyTheTail(t *testing.T) {
	var all strings.Builder
	for i := range 40_000 {
		fmt.Fprintf(&all, "line number %d of the output\n", i)
	}
	text := all.String()
	r := rextest.New(t, catalog)
	r.Handle(formatMethod, func(jsontext.Value) (any, error) {
		return map[string]any{"content": text[:1000], "id": 0, "total": len(text)}, nil
	})
	lowest := len(text)
	r.Handle(blobMethod, func(p jsontext.Value) (any, error) {
		var req struct {
			Args struct {
				Offset int `json:"offset"`
			} `json:"args"`
		}
		if err := json.Unmarshal(p, &req); err != nil {
			return nil, err
		}
		lowest = min(lowest, req.Args.Offset)
		end := min(len(text), req.Args.Offset+100_000)
		return map[string]any{"data": text[req.Args.Offset:end], "eof": end == len(text)}, nil
	})
	cs := connect(t, r, ReadOnly)
	got, isErr := callTool(t, cs, "terminal_capture", map[string]any{"session_id": "s", "block_id": "b", "lines": 2})
	require.False(t, isErr)
	require.Equal(t, "line number 39998 of the output\nline number 39999 of the output", got)
	require.Equal(t, len(text)-tailBytes, lowest)
}
