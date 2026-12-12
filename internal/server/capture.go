package server

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	formatMethod = "com.superlogical.terminal.format"
	blobMethod   = "com.superlogical.terminal.blob_read"

	// blockReplyMax is the most a terminal puts in one reply.
	blockReplyMax = 983040
	// tailBytes is how much of an output too long for one reply is searched
	// for its last lines.
	tailBytes = 512 << 10

	defaultLines = 200
)

var captureTool = &mcp.Tool{
	Name: "terminal_capture",
	Description: "Read the last lines of a terminal's screen and scrollback as plain text, " +
		"without blank lines at the end, going back 512 KiB at most once the output passes 960 KiB. terminal_format returns everything, or colors.",
	Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
}

type captureInput struct {
	SessionID string `json:"session_id" jsonschema:"The session that holds the block."`
	BlockID   string `json:"block_id" jsonschema:"The terminal to read."`
	Lines     int    `json:"lines,omitempty" jsonschema:"How many lines to return, counted from the end. Defaults to 200."`
}

func (s *Server) capture(ctx context.Context, _ *mcp.CallToolRequest, in captureInput) (*mcp.CallToolResult, any, error) {
	text, err := s.terminalTail(ctx, in)
	if err != nil {
		return failure(err, nil), nil, nil
	}
	if in.Lines <= 0 {
		in.Lines = defaultLines
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: lastLines(text, in.Lines)}},
	}, nil, nil
}

func (s *Server) terminalTail(ctx context.Context, in captureInput) (string, error) {
	var first struct {
		Content string `json:"content"`
		ID      *int64 `json:"id"`
		Total   int    `json:"total"`
	}
	args := map[string]any{"trim": true, "unwrap": true, "max_bytes": blockReplyMax}
	if err := s.blockCall(ctx, formatMethod, in, args, &first); err != nil {
		return "", err
	}
	if first.ID == nil {
		return first.Content, nil
	}
	var tail strings.Builder
	for offset := max(0, first.Total-tailBytes); offset < first.Total; {
		var part struct {
			Data string `json:"data"`
		}
		args := map[string]any{"id": *first.ID, "offset": offset, "max_bytes": blockReplyMax}
		if err := s.blockCall(ctx, blobMethod, in, args, &part); err != nil {
			return "", err
		}
		if part.Data == "" {
			break
		}
		tail.WriteString(part.Data)
		offset += len(part.Data)
	}
	_, whole, _ := strings.Cut(tail.String(), "\n")
	return whole, nil
}

func (s *Server) blockCall(ctx context.Context, method string, in captureInput, args map[string]any, out any) error {
	payload, err := json.Marshal(map[string]any{"session_id": in.SessionID, "block_id": in.BlockID, "args": args})
	if err != nil {
		return err
	}
	result, err := s.call(ctx, method, payload)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(result, out); err != nil {
		return fmt.Errorf("read %s result: %w", method, err)
	}
	return nil
}

// lastLines returns the last n lines of text, not counting blank ones at its
// end.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, " \r\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
