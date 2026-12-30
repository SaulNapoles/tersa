package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reqLine(id string, write, read, out int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":%q,"model":"m","usage":{"input_tokens":0,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d,"cache_creation":{"ephemeral_1h_input_tokens":0}},"content":[{"type":"tool_use","id":"t%s","name":"Bash"}]}}`+"\n", id, write, read, out, id)
}

func resultLine(id, text string) string {
	return fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t%s","content":%q}]}}`+"\n", id, text)
}

func TestReadSessionCountsOnce(t *testing.T) {
	a := reqLine("1", 1000, 0, 1) + reqLine("1", 1000, 0, 10) + resultLine("1", "hello") + "not json\n" + reqLine("2", 100, 1000, 10)
	seen := map[string]bool{}
	s1 := readSession(strings.NewReader(a), seen)
	s2 := readSession(strings.NewReader(a+reqLine("3", 100, 1100, 10)), seen) // a fork of the first
	r := analyze([]session{s1, s2})
	if r.requests != 3 {
		t.Fatalf("requests = %d, want 3", r.requests)
	}
	if want := rateWrite5m*1200 + rateRead*2100 + rateOutput*30; math.Abs(r.total()-want) > 0.01 {
		t.Fatalf("total = %v, want %v", r.total(), want)
	}
	if len(s1.results) != 1 || len(s2.results) != 0 || s1.results[0].chars != 5 {
		t.Fatalf("results: %v %v", s1.results, s2.results)
	}
}

func longSession(n int) []session {
	var b strings.Builder
	ctx := 40000
	b.WriteString(reqLine("0", ctx, 0, 300))
	for i := 1; i < n; i++ {
		b.WriteString(reqLine(fmt.Sprint(i), 2000, ctx, 300))
		ctx += 2000
	}
	return []session{readSession(strings.NewReader(b.String()), map[string]bool{})}
}

func TestSimulate(t *testing.T) {
	long := longSession(200) // grows to 440k
	real := analyze(long).total()
	if now := simulate(long, 0); math.Abs(now-real) > real*0.001 {
		t.Errorf("without a window it must match what happened: %v, %v", now, real)
	}
	if s := saving(long, 200000); s < 0.2 || s > 0.7 {
		t.Errorf("long session: saving %v", s)
	}
	if s := saving(longSession(20), 200000); s != 0 {
		t.Errorf("a short session has nothing to gain, got %v", s)
	}
	if out := formatCost(analyze(long), 30); !strings.Contains(out, "tersa tune --window 200k") {
		t.Error(out)
	}
	if out := formatCost(analyze(longSession(20)), 30); strings.Contains(out, "tune --window") {
		t.Error("must not suggest a change that saves nothing:\n" + out)
	}
	formatCost(analyze(nil), 30)
}

func TestParseWindow(t *testing.T) {
	for in, want := range map[string]int{"200k": 200000, "150000": 150000, "1M": 1000000, "200": 0, "50k": 0, "2m": 0, "x": 0, "": 0} {
		if got, err := parseWindow(in); got != want || (err == nil) != (want > 0) {
			t.Errorf("%q: %d, %v", in, got, err)
		}
	}
}

func TestTuneSettings(t *testing.T) {
	orig := []byte("{\n  \"theme\": \"dark\",\n  \"modelSettings\": {\n    \"opus\": {\n      \"autoCompactWindow\": 500000\n    }\n  }\n}\n")
	out, over, err := tuneSettings(orig, 200000)
	if err != nil || !strings.Contains(string(out), `"autoCompactWindow": 200000`) || len(over) != 1 {
		t.Fatalf("%s %v %v", out, over, err)
	}
	back, _, _ := tuneSettings(out, 0)
	if string(back) != string(orig) {
		t.Errorf("undo must restore the file:\n%s", back)
	}
	if _, _, err := tuneSettings([]byte("{broken"), 200000); err == nil {
		t.Error("broken settings must not be rewritten")
	}
}

func TestLoadSessions(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string, age time.Duration) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		_ = os.Chtimes(p, at, at)
	}
	write("-x-Shop/a.jsonl", reqLine("1", 1000, 0, 1), 0)
	write("-x-Shop/b.jsonl", reqLine("1", 1000, 0, 1)+reqLine("2", 1000, 0, 1), 0) // resumed
	write("-x-Shop/old.jsonl", reqLine("3", 1000, 0, 1), 90*24*time.Hour)
	write("-x-shop-notes.txt", "no", 0)
	write("-x-blog/c.jsonl", reqLine("4", 1000, 0, 1), 0)
	since := time.Now().Add(-24 * time.Hour)
	for project, want := range map[string]int{"": 3, "shop": 2, "blog": 1, "none": 0} {
		all, err := loadSessions(root, project, since)
		if err != nil || analyze(all).requests != want {
			t.Errorf("%q: %d requests, want %d (%v)", project, analyze(all).requests, want, err)
		}
	}
	if _, err := loadSessions(filepath.Join(root, "missing"), "", since); err == nil {
		t.Error("a missing folder is an error")
	}
}

func TestTune(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	file := filepath.Join(dir, "settings.json")
	orig := "{\n  \"theme\": \"dark\"\n}\n"
	if err := os.WriteFile(file, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	run := func(window int, dry bool, want string) {
		t.Helper()
		out := capture(t, func() {
			if err := tune(window, dry); err != nil {
				t.Error(err)
			}
		})
		if !strings.Contains(out, want) {
			t.Errorf("tune(%d, %v): %s", window, dry, out)
		}
	}
	run(200000, true, "would change")
	if read() != orig {
		t.Errorf("--dry-run wrote: %s", read())
	}
	run(200000, false, "autoCompactWindow = 200000")
	if !strings.Contains(read(), `"autoCompactWindow": 200000`) || !strings.Contains(read(), "dark") {
		t.Errorf("not written: %s", read())
	}
	run(200000, false, "nothing to change")
	run(0, false, "removed")
	if read() != orig {
		t.Errorf("undo: %s", read())
	}
	_ = os.WriteFile(file, []byte("{broken"), 0o600)
	if err := tune(200000, false); err == nil || read() != "{broken" {
		t.Errorf("a broken file must stay as it is: %v, %s", err, read())
	}
}
