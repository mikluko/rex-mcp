package rex

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
)

// Catalog is a server's description of the methods it answers.
type Catalog struct {
	Methods    []Method    `json:"methods"`
	BlockTypes []BlockType `json:"block_types"`
}

// Method describes one method of the server itself.
type Method struct {
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	InputSchema    jsontext.Value `json:"input_schema"`
	RequestExample string         `json:"request_example"`
	Notes          []string       `json:"validation_notes"`
	// Local marks a method the server answers only over its local socket.
	Local bool `json:"local"`
}

// BlockType describes the methods that one creator's blocks provide.
type BlockType struct {
	Creator string        `json:"creator"`
	Methods []BlockMethod `json:"methods"`
}

// BlockMethod describes a method of a block. A call carries ArgsSchema's
// arguments under args, beside the session_id and block_id that name the block.
type BlockMethod struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	ArgsSchema  jsontext.Value `json:"args_schema"`
	Notes       []string       `json:"validation_notes"`
	Invoke      struct {
		Method string `json:"method"`
	} `json:"invoke"`
}

// Catalog fetches the server's current description of itself.
func (e Endpoint) Catalog(ctx context.Context) (*Catalog, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.base+"/api/help", nil)
	if err != nil {
		return nil, err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch method catalog: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch method catalog: server answered %s", resp.Status)
	}
	var c Catalog
	if err := json.UnmarshalRead(resp.Body, &c); err != nil {
		return nil, fmt.Errorf("read method catalog: %w", err)
	}
	return &c, nil
}
