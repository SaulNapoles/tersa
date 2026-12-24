package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectName(t *testing.T) {
	root := filepath.Join(t.TempDir(), "webshop")
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.MkdirAll(filepath.Join(root, "src", "app"), 0o755)
	if got := projectName(filepath.Join(root, "src", "app")); got != "webshop" {
		t.Errorf("inside a repo: got %q", got)
	}
	plain := filepath.Join(t.TempDir(), "notas")
	os.MkdirAll(plain, 0o755)
	if got := projectName(plain); got != "notas" {
		t.Errorf("outside a repo: got %q", got)
	}
	if got := projectName(""); got != noProject {
		t.Errorf("empty: got %q", got)
	}
}

func TestStatsTotalsAndProjects(t *testing.T) {
	log := strings.Join([]string{
		"2026-12-22T23:00:00-07:00 hook 30000 4000", // old line, no project
		"2026-12-22T23:01:00-07:00 hook 20000 4000 webshop",
		"2026-12-22T23:02:00-07:00 compact 10000 2000 webshop",
		"2026-12-22T23:03:00-07:00 hook 8000 4000 blog",
		"2026-12-22T23:04:00-07:00 run 0 0 webshop",
		"2026-12-22T23:05:00-07:00 run_batch 0 0 blog",
		"2026-12-22T23:06:00-07:00 hook 9000 4000 Mis Proyectos", // folder with a space
		"garbage line",
	}, "\n")
	st := parseStats([]byte(log))
	if st.total.outputs != 5 || st.total.orig != 77000 || st.total.out != 18000 {
		t.Fatalf("total: %+v", st.total)
	}
	if b := st.byProject["webshop"]; b == nil || b.outputs != 2 || b.saved() != 24000 {
		t.Fatalf("webshop: %+v", b)
	}
	if st.byProject["Mis Proyectos"] == nil || st.byProject[noProject] == nil {
		t.Fatalf("projects: %v", st.byProject)
	}
	out := formatStats(st, "")
	for _, want := range []string{"Total: 5 outputs · 77000 → 18000 chars (77% smaller) · ≈ 14750 tokens saved", "By project:", "webshop", "blog", "(no project)", "MCP tool calls: run 1 · run_batch 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// most saved first: (no project) saved 26000, webshop 24000
	if strings.Index(out, "(no project)") > strings.Index(out, "  webshop") {
		t.Errorf("projects should be sorted by savings:\n%s", out)
	}
	one := formatStats(st, "WEBSHOP")
	if !strings.HasPrefix(one, "webshop: 2 outputs") || !strings.Contains(one, "run calls: 1") || strings.Contains(one, "blog") {
		t.Errorf("--project webshop:\n%s", one)
	}
	if missing := formatStats(st, "toropez"); !strings.Contains(missing, `No savings recorded for "toropez"`) {
		t.Errorf("missing project: %s", missing)
	}
	longer := formatStats(parseStats([]byte("2026-12-22T23:01:00-07:00 hook 2200 3900 webshop\n")), "")
	if !strings.Contains(longer, "2200 → 3900 chars: more than a preview") || strings.Contains(longer, "smaller") {
		t.Errorf("an output that got longer:\n%s", longer)
	}
	if formatStats(parseStats(nil), "") != "No data yet.\n" {
		t.Error("empty log")
	}
}

// In a sandbox that only allows the temporary folder, savings are noted there
// and the next hook, which runs outside, brings them back.
func TestUsageInASandbox(t *testing.T) {
	tmp, home := t.TempDir(), filepath.Join(t.TempDir(), "cache")
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERSA_HOME", blocked)
	logStat("wrap", 9000, 300, "")
	logStat("wrap", 8000, 200, "")
	collectUsage() // still inside: nothing can be moved
	pruneStore()
	if data, _ := os.ReadFile(tempUsageFile()); strings.Count(string(data), "\n") != 2 {
		t.Fatalf("inside the sandbox: %q", data)
	}
	t.Setenv("TERSA_HOME", home)
	logStat("hook", 7000, 100, "")
	markSeen("codex")
	data, _ := os.ReadFile(usageFile())
	if st := parseStats(data); st.total.outputs != 3 || st.total.orig != 24000 {
		t.Errorf("after the next hook: %q", data)
	}
	if left, _ := os.ReadDir(tempStoreDir()); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestHookRecordsProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TERSA_HOME", home)
	root := filepath.Join(t.TempDir(), "webshop")
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	ev := []byte(strings.Replace(string(hookEvent("npm test", bigLog(), "", false)), `"hook_event_name"`, `"cwd":"`+filepath.ToSlash(root)+`","hook_event_name"`, 1))
	if _, ok := hookResponse(ev); !ok {
		t.Fatal("expected a rewrite")
	}
	data, _ := os.ReadFile(filepath.Join(home, "usage.log"))
	if !strings.HasSuffix(strings.TrimSpace(string(data)), " webshop") {
		t.Fatalf("usage.log: %q", data)
	}
}
