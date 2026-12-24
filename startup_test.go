package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStartupSources(t *testing.T) {
	line := func(v any) string { b, _ := json.Marshal(v); return string(b) + "\n" }
	att := func(a map[string]any) string { return line(map[string]any{"type": "attachment", "attachment": a}) }
	transcript := att(map[string]any{"type": "deferred_tools_delta", "addedLines": []string{"mcp__claude_ai_My_Mail__send", "mcp__0a1b-2c__read", "CronCreate"}}) +
		att(map[string]any{"type": "mcp_instructions_delta", "addedNames": []string{"claude.ai My Mail", "0a1b-2c"}, "addedBlocks": []string{strings.Repeat("x", 400), `This connector is named "Drive".`}}) +
		att(map[string]any{"type": "skill_listing", "content": strings.Repeat("s", 800)}) +
		att(map[string]any{"type": "instructions", "files": []map[string]any{{"path": "/p/app/CLAUDE.md", "content": strings.Repeat("c", 40)}}}) +
		line(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "model": "x", "usage": map[string]any{"cache_read_input_tokens": 60000, "output_tokens": 10}}}) +
		att(map[string]any{"type": "skill_listing", "content": strings.Repeat("later", 800)})
	s := readSession(strings.NewReader(transcript), map[string]bool{})
	want := map[string]int{"connector My Mail": 400 + 29, "connector Drive": 32 + 19, "skills": 800, "file app/CLAUDE.md": 40}
	for k, n := range want {
		if s.start[k] != n {
			t.Errorf("%s: %d, want %d (%v)", k, s.start[k], n, s.start)
		}
	}
	if len(s.start) != len(want) {
		t.Errorf("unexpected sources: %v", s.start)
	}
	r := analyze([]session{s})
	r.start["skills"] = 5000 // enough to be worth listing
	text := formatCost(r, 30)
	for _, w := range []string{"start at 60k tokens", "5.0k  skills", "connectors (/mcp, or claude.ai settings): My Mail 0.1k, Drive"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in\n%s", w, text)
		}
	}
}
