package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// These texts travel with every request, so each word has to earn its place.
const serverInstructions = `Shell commands with compact output.
- Tests, builds, installs, logs: use run. Bash cuts failing commands to 10,000 chars and can lose the final summary; run keeps errors, file:line and the end.
- 2+ independent commands: use run_batch, one call instead of many.
- Need omitted lines ("show id=…")? Call show, don't rerun.
- Large file: outline first, then read only the lines you need.`

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func toolList() []map[string]any {
	meta := map[string]any{"anthropic/alwaysLoad": true}
	common := func(extra map[string]any) map[string]any {
		p := map[string]any{
			"cwd":         prop("string", "Working directory. cd persists between run calls."),
			"timeout_sec": prop("integer", "Per command: default 120, max 1800."),
			"max_chars":   prop("integer", "Output budget. Leave unset: it adapts to the command."),
		}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	return []map[string]any{
		{
			"name":        "run",
			"description": "Run a shell command. Returns compact output (noise folded; start, end and errors kept) and the exit code. The full output is saved for show.",
			"inputSchema": map[string]any{"type": "object", "properties": common(map[string]any{
				"command": prop("string", "Command line."),
			}), "required": []string{"command"}},
			"_meta": meta,
		},
		{
			"name":        "run_batch",
			"description": "Run several independent shell commands in one call, with one compact report.",
			"inputSchema": map[string]any{"type": "object", "properties": common(map[string]any{
				"commands": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "2 to 20 commands."},
				"parallel": prop("boolean", "Default true. false: in order, keeping cd/export."),
			}), "required": []string{"commands"}},
			"_meta": meta,
		},
		{
			"name":        "show",
			"description": "Read a saved full output by line range and/or regexp.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"id":        prop("string", "Output id."),
				"lines":     prop("string", "120-200, 300- or 45."),
				"grep":      prop("string", "Regexp."),
				"context":   prop("integer", "Lines around matches (default 2)."),
				"max_chars": prop("integer", "Default 12000."),
			}, "required": []string{"id"}},
			"_meta": meta,
		},
		{
			"name":        "outline",
			"description": "Map a file (functions, classes, headings with line numbers) or a directory (tree with file counts).",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"path":      prop("string", "File or directory."),
				"depth":     prop("integer", "Default 3."),
				"max_chars": prop("integer", "Default 8000."),
			}, "required": []string{"path"}},
			"_meta": meta,
		},
	}
}

type toolArgs struct {
	Command    string   `json:"command"`
	Commands   []string `json:"commands"`
	Parallel   *bool    `json:"parallel"`
	Cwd        string   `json:"cwd"`
	TimeoutSec int      `json:"timeout_sec"`
	MaxChars   int      `json:"max_chars"`
	ID         string   `json:"id"`
	Lines      string   `json:"lines"`
	Grep       string   `json:"grep"`
	Context    *int     `json:"context"`
	Path       string   `json:"path"`
	Depth      int      `json:"depth"`
}

func clampTimeout(sec int) time.Duration {
	if sec <= 0 {
		sec = 120
	}
	if sec > 1800 {
		sec = 1800
	}
	return time.Duration(sec) * time.Second
}

// callTool executes a tool and returns its text and whether it is an error.
func callTool(s *Session, name string, raw json.RawMessage) (string, bool) {
	var a toolArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
	}
	logUsage(name, s.Cwd())
	switch name {
	case "run":
		if strings.TrimSpace(a.Command) == "" {
			return "missing command", true
		}
		max := a.MaxChars
		if max <= 0 {
			max = intentBudget(a.Command, 6000)
		}
		r := s.Run(a.Command, a.Cwd, clampTimeout(a.TimeoutSec), true)
		return Format(r, max, false), false
	case "run_batch":
		if len(a.Commands) == 0 {
			return "missing commands", true
		}
		if len(a.Commands) > 20 {
			return "at most 20 commands per batch", true
		}
		par := true
		if a.Parallel != nil {
			par = *a.Parallel
		}
		max := a.MaxChars
		if max <= 0 {
			max = 12000
			for _, c := range a.Commands {
				max = intentBudget(c, max)
			}
		}
		return s.RunBatch(a.Commands, a.Cwd, clampTimeout(a.TimeoutSec), par, max), false
	case "show":
		ctx := 2
		if a.Context != nil {
			ctx = *a.Context
		}
		out, err := Show(ShowOptions{ID: a.ID, Lines: a.Lines, Grep: a.Grep, Context: ctx, MaxChars: a.MaxChars})
		if err != nil {
			return err.Error(), true
		}
		return out, false
	case "outline":
		p := a.Path
		if p == "" {
			return "missing path", true
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.Cwd(), p)
		}
		out, err := Outline(p, a.MaxChars, a.Depth)
		if err != nil {
			return err.Error(), true
		}
		return out, false
	}
	return "unknown tool: " + name, true
}

// answerTo handles one request. A mistake of ours is an error for that request:
// the server, and the commands that are running, go on.
func answerTo(s *Session, m rpcMsg) (r rpcResp) {
	r = rpcResp{ID: m.ID, Error: &rpcErr{-32603, "tersa failed; use another tool for this"}}
	safely(func() {
		res, rerr := handle(s, m)
		r.Result, r.Error = res, rerr
	})
	return r
}

// serveMCP speaks MCP (JSON-RPC 2.0, one message per line) on stdin/stdout.
func serveMCP(in io.Reader, out io.Writer) error {
	s := NewSession("")
	defer s.Close()
	var wmu sync.Mutex
	enc := json.NewEncoder(out)
	send := func(r rpcResp) {
		wmu.Lock()
		defer wmu.Unlock()
		r.JSONRPC = "2.0"
		_ = enc.Encode(r)
	}
	var wg sync.WaitGroup
	rd := bufio.NewReader(in)
	for {
		line, err := rd.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var m rpcMsg
			if jerr := json.Unmarshal(line, &m); jerr != nil {
				send(rpcResp{ID: json.RawMessage("null"), Error: &rpcErr{-32700, "parse error"}})
			} else if len(m.ID) > 0 && m.Method != "" {
				wg.Add(1)
				go func(m rpcMsg) {
					defer wg.Done()
					send(answerTo(s, m))
				}(m)
			}
			// notifications (no id) and responses need no answer
		}
		if err != nil {
			wg.Wait()
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func handle(s *Session, m rpcMsg) (any, *rpcErr) {
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		pv := p.ProtocolVersion
		if pv == "" {
			pv = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "tersa", "version": version},
			"instructions":    serverInstructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolList()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &rpcErr{-32602, "invalid params"}
		}
		text, isErr := callTool(s, p.Name, p.Arguments)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}, nil
	case "resources/list":
		return map[string]any{"resources": []any{}}, nil
	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil
	}
	return nil, &rpcErr{-32601, fmt.Sprintf("method not found: %s", m.Method)}
}

// logUsage appends a line to a local usage log, for `tersa stats`.
func logUsage(event, dir string) { logStat(event, 0, 0, dir) }

// logStat records one event with the characters before and after compaction
// and the project (folder) it happened in.
func logStat(event string, orig, out int, dir string) {
	if os.Getenv("TERSA_NO_STATS") != "" {
		return
	}
	f, err := openUsage(usageFile())
	if err != nil { // some agents run commands in a sandbox: see collectUsage
		if f, err = openUsage(tempUsageFile()); err != nil {
			return
		}
	}
	fmt.Fprintf(f, "%s %s %d %d %s\n", time.Now().Format(time.RFC3339), event, orig, out, projectName(dir))
	f.Close()
}
