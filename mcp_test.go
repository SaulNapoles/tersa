package main

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func rpc(t *testing.T, reqs ...string) []map[string]any {
	t.Helper()
	t.Setenv("TERSA_HOME", t.TempDir())
	in := strings.NewReader(strings.Join(reqs, "\n") + "\n")
	pr, pw := io.Pipe()
	go func() { serveMCP(in, pw); pw.Close() }()
	var out []map[string]any
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("bad json from server: %s", sc.Text())
		}
		out = append(out, m)
	}
	return out
}

func byID(resps []map[string]any, id float64) map[string]any {
	for _, r := range resps {
		if r["id"] == id {
			return r
		}
	}
	return nil
}

func TestMCPHandshakeAndList(t *testing.T) {
	resps := rpc(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"nope"}`,
	)
	if len(resps) != 3 {
		t.Fatalf("expected 3 responses (no reply to notification), got %d: %v", len(resps), resps)
	}
	init := byID(resps, 1)["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" || init["instructions"] == "" {
		t.Fatalf("initialize: %v", init)
	}
	tools := byID(resps, 2)["result"].(map[string]any)["tools"].([]any)
	names := []string{}
	for _, tl := range tools {
		m := tl.(map[string]any)
		names = append(names, m["name"].(string))
		if m["_meta"].(map[string]any)["anthropic/alwaysLoad"] != true {
			t.Errorf("%s not alwaysLoad", m["name"])
		}
	}
	if strings.Join(names, ",") != "run,run_batch,show,outline" {
		t.Fatalf("tools: %v", names)
	}
	if byID(resps, 3)["error"] == nil {
		t.Fatal("unknown method must return an error")
	}
}

func TestMCPToolCalls(t *testing.T) {
	resps := rpc(t,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"run","arguments":{"command":"echo hola; exit 3"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"run_batch","arguments":{"commands":["echo uno","echo dos"]}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"show","arguments":{"id":"00000000"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"run","arguments":{}}}`,
	)
	text := func(id float64) (string, bool) {
		r := byID(resps, id)["result"].(map[string]any)
		c := r["content"].([]any)[0].(map[string]any)
		return c["text"].(string), r["isError"].(bool)
	}
	if s, e := text(1); s != "hola\n[exit 3]" || e {
		t.Fatalf("run: %q err=%v", s, e)
	}
	if s, _ := text(2); !strings.Contains(s, "uno") || !strings.Contains(s, "dos") || !strings.Contains(s, "2 exited 0") {
		t.Fatalf("batch: %q", s)
	}
	if _, e := text(3); !e {
		t.Fatal("show of missing id should be an error")
	}
	if _, e := text(4); !e {
		t.Fatal("run without command should be an error")
	}
}

func TestMCPMistake(t *testing.T) {
	hideMistakes = true
	defer func() { hideMistakes = false }()
	m := rpcMsg{ID: json.RawMessage("7"), Method: "tools/call", Params: json.RawMessage(`{"name":"run","arguments":{"command":"echo a"}}`)}
	r := answerTo(nil, m) // without a session it fails inside
	if string(r.ID) != "7" || r.Result != nil || r.Error == nil {
		t.Errorf("%+v", r)
	}
}
