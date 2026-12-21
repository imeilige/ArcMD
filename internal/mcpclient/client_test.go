package mcpclient

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClientStdio(t *testing.T) {
	if os.Getenv("ARCMD_MCP_HELPER") == "1" {
		runHelper()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Start(ctx, ServerConfig{
		Command: exe,
		Args:    []string{"-test.run=TestClientStdio"},
		Env:     map[string]string{"ARCMD_MCP_HELPER": "1"},
		Timeout: 4 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0].Name != "list_tasks" {
		t.Fatalf("ListTools = %+v, %v", tools, err)
	}
	res, err := c.CallTool(ctx, "list_tasks", map[string]any{"status": "open"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := res.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"title":"Write docs"`) {
		t.Fatalf("unexpected result: %s", raw)
	}
}

func runHelper() {
	in := json.NewDecoder(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for {
		var req map[string]json.RawMessage
		if err := in.Decode(&req); err != nil {
			return
		}
		var method string
		_ = json.Unmarshal(req["method"], &method)
		var id json.RawMessage
		if raw, ok := req["id"]; ok {
			id = raw
		}
		var result any
		switch method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "list_tasks",
				"description": "List tasks",
				"inputSchema": map[string]any{"type": "object"},
			}}}
		case "tools/call":
			result = map[string]any{
				"content": []map[string]any{{
					"type": "text",
					"text": `{"tasks":[{"id":"1","title":"Write docs","status":"open"}]}`,
				}},
			}
		}
		if len(id) == 0 {
			continue
		}
		_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
}
