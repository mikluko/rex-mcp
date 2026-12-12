package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sarak.sh/mikluko/rex-mcp/internal/rex"
)

// binding is one tool and the method it calls.
type binding struct {
	tool   *mcp.Tool
	method string
	notes  []string
}

// bindings derives the tools that access allows from a catalog. Two methods
// whose short tool names collide both take their full names.
func bindings(c *rex.Catalog, access Access) ([]binding, error) {
	var out []binding
	taken := map[string]int{}
	add := func(short, method, description string, schema jsontext.Value, notes []string) {
		taken[short]++
		out = append(out, binding{
			tool: &mcp.Tool{
				Name:        short,
				Description: description,
				InputSchema: schema,
				Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly[method]},
			},
			method: method,
			notes:  notes,
		})
	}
	for _, m := range c.Methods {
		if access.allows(m.Name, m.Local) {
			add(toolName(m.Name), m.Name, describe(m), m.InputSchema, m.Notes)
		}
	}
	for _, t := range c.BlockTypes {
		for _, m := range t.Methods {
			if !access.allows(m.Invoke.Method, false) {
				continue
			}
			schema, err := blockSchema(m.ArgsSchema)
			if err != nil {
				return nil, fmt.Errorf("schema of %s: %w", m.Invoke.Method, err)
			}
			add(blockToolName(t.Creator, m.Name), m.Invoke.Method, m.Description, schema, m.Notes)
		}
	}
	for i := range out {
		if taken[out[i].tool.Name] > 1 {
			out[i].tool.Name = toolName(out[i].method)
		}
	}
	return out, nil
}

// toolName replaces the dots of a method name, which the Claude API refuses in
// a tool name.
func toolName(method string) string { return strings.ReplaceAll(method, ".", "_") }

func blockToolName(creator, method string) string {
	return toolName(creator[strings.LastIndex(creator, ".")+1:] + "." + method)
}

func describe(m rex.Method) string {
	if m.RequestExample == "" {
		return m.Description
	}
	example := jsontext.Value(m.RequestExample)
	if err := example.Compact(); err != nil {
		return m.Description
	}
	return m.Description + "\n\nExample arguments: " + string(example)
}

// blockSchema is the schema of a whole block method call, given that of its
// args.
func blockSchema(args jsontext.Value) (jsontext.Value, error) {
	var shape struct {
		Required []string `json:"required"`
	}
	if len(args) == 0 {
		args = jsontext.Value(`{"type":"object"}`)
	}
	if err := json.Unmarshal(args, &shape); err != nil {
		return nil, err
	}
	required := []string{"session_id", "block_id"}
	if len(shape.Required) > 0 {
		required = append(required, "args")
	}
	return json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"session_id": map[string]any{"type": "string", "description": "The session that holds the block."},
			"block_id":   map[string]any{"type": "string", "description": "The block to call the method on."},
			"args":       args,
		},
		"required":             required,
		"additionalProperties": false,
	}, json.Deterministic(true))
}
