package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func mcpSession(t *testing.T, lines ...string) map[string]map[string]any {
	t.Helper()
	t.Setenv("FLINT_HOME", t.TempDir())
	var out strings.Builder
	if err := serveMCP(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	replies := map[string]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("not a message a line: %q", line)
		}
		if r["jsonrpc"] != "2.0" {
			t.Errorf("no version in %q", line)
		}
		id, _ := json.Marshal(r["id"])
		replies[string(id)] = r
	}
	return replies
}

func TestMCPSession(t *testing.T) {
	r := mcpSession(t,
		`{"jsonrpc":"2.0","id":0,"method":"server/discover","params":{}}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"two","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"flint_policy","arguments":{"action":"read","name":"all"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"flint_turn","arguments":{"onn":true}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`nonsense`,
	)
	if len(r) != 9 {
		t.Errorf("%d replies: %v", len(r), r)
	}
	// What sends a client of a newer revision back to initialize.
	if e, _ := r["0"]["error"].(map[string]any); e["code"] != float64(-32601) {
		t.Errorf("an unknown method: %v", r["0"])
	}
	if got := r["1"]["result"].(map[string]any)["protocolVersion"]; got != "2025-03-26" {
		t.Errorf("version %v", got)
	}
	if got := r["7"]["result"].(map[string]any)["protocolVersion"]; got != mcpVersions[0] {
		t.Errorf("version for a client unknown here: %v", got)
	}
	if got := len(r[`"two"`]["result"].(map[string]any)["tools"].([]any)); got != len(mcpTools) {
		t.Errorf("%d tools", got)
	}
	if r["3"]["result"] == nil || r["4"]["error"] == nil || r["null"]["error"] == nil {
		t.Errorf("%v %v %v", r["3"], r["4"], r["null"])
	}
	if s, _ := json.Marshal(r["5"]); !strings.Contains(string(s), "MATCH,PROXY") || strings.Contains(string(s), `"isError":true`) {
		t.Errorf("%s", s)
	}
	if s, _ := json.Marshal(r["6"]); !strings.Contains(string(s), `"isError":true`) {
		t.Errorf("a slip in an argument passed for done: %s", s)
	}
}

func TestToolsAreDescribed(t *testing.T) {
	for _, tool := range mcpTools {
		var schema struct {
			Type       string
			Properties map[string]any
			Required   []string
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil || schema.Type != "object" {
			t.Errorf("%s: %v in %s", tool.Name, err, tool.InputSchema)
		}
		for _, name := range schema.Required {
			if schema.Properties[name] == nil {
				t.Errorf("%s needs %s and does not describe it", tool.Name, name)
			}
		}
		if tool.Annotations.ReadOnly && tool.Annotations.Destructive {
			t.Errorf("%s reads and destroys", tool.Name)
		}
	}
}
