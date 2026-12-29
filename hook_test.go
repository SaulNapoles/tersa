package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func bigLog() string {
	var b strings.Builder
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&b, "  ✓ test case number %d passes (%dms)\n", i, i%13)
	}
	b.WriteString("Tests: 3000 passed, 3000 total\n")
	return b.String()
}

func TestHookCompactsLargeBashOutput(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	resp, ok := hookResponse(hookEvent("npm test", bigLog(), "", false))
	if !ok {
		t.Fatal("expected a rewrite")
	}
	hso := resp["hookSpecificOutput"].(map[string]any)
	if hso["hookEventName"] != "PostToolUse" {
		t.Fatal("wrong event name")
	}
	up := hso["updatedToolOutput"].(map[string]any)
	out := up["stdout"].(string)
	if len(out) > 300 || !strings.Contains(out, "Tests: 3000 passed") || !strings.Contains(out, "[whole output, to count or filter: `"+selfCommand()+" show ") || !strings.Contains(out, " --all | …`]") {
		t.Fatalf("len %d:\n%s", len(out), out)
	}
	// keeps the other fields of the Bash result shape
	for _, k := range []string{"interrupted", "isImage", "noOutputExpected", "stderr"} {
		if _, ok := up[k]; !ok {
			t.Errorf("lost field %s", k)
		}
	}
	// the JSON must encode
	if _, err := json.Marshal(resp); err != nil {
		t.Fatal(err)
	}
}

func TestHookLeavesSmallAndSpecialOutputAlone(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	cases := map[string][]byte{
		"small":      hookEvent("ls", "a\nb\n", "", false),
		"background": hookEvent("npm test", bigLog(), "", true),
		"raw":        hookEvent("cat big.log # tersa:raw", bigLog(), "", false),
		"show":       hookEvent("tersa show 1a2b3c4d -l 1-900", bigLog(), "", false),
		"notbash":    []byte(`{"hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{},"tool_response":{"x":1}}`),
		"garbage":    []byte(`not json`),
	}
	for name, ev := range cases {
		if _, ok := hookResponse(ev); ok {
			t.Errorf("%s: should not rewrite", name)
		}
	}
}

func TestHookUnchangedIfLittleToGain(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	// 4,100 chars of unique lines: over the threshold, but digest can't save much
	var b strings.Builder
	for i := 0; b.Len() < 4100; i++ {
		fmt.Fprintf(&b, "unique line %d %s\n", i, strings.Repeat("z", i%5))
	}
	if _, ok := hookResponse(hookEvent("cat x", b.String(), "", false)); ok {
		t.Error("should not rewrite when saving is tiny")
	}
}

func TestHookSmallOutputLossless(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var b strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "internal/some/long/folder/file.go:%d:call%d()\n", i, i)
	}
	resp, ok := hookResponse(hookEvent("grep -rn call internal", b.String(), "", false))
	if !ok {
		t.Fatal("expected grouping")
	}
	out := resp["hookSpecificOutput"].(map[string]any)["updatedToolOutput"].(map[string]any)["stdout"].(string)
	for i := 0; i < 30; i++ {
		if !strings.Contains(out, fmt.Sprintf("  %d:call%d()", i, i)) {
			t.Errorf("lost match %d", i)
		}
	}
	if strings.Contains(out, "tersa") || strings.Contains(out, "omitted") {
		t.Error("nothing was omitted, so there is nothing to explain")
	}
	if _, ok := hookResponse(hookEvent("git status", strings.Repeat("some text\nother text\n", 30), "", false)); ok {
		t.Error("no gain, no rewrite")
	}
}

// One more turn costs more than a few characters: medium outputs stay whole.
func TestHookNeedsAWorthwhileSaving(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var b strings.Builder
	for i := 0; b.Len() < 5500; i++ {
		fmt.Fprintf(&b, "%s step %d\n", strings.Repeat("abcdefgh "[:i%9], 1+i%4), i)
	}
	if _, ok := hookResponse(hookEvent("make", b.String(), "", false)); ok {
		t.Error("5,500 chars are not worth a cut")
	}
}

func TestHookGroupsWithoutLosingAnything(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var b strings.Builder
	for i := 0; i < 260; i++ {
		fmt.Fprintf(&b, "test/some/long/folder/file%d.js:%d: res.send(value%d)\n", i/20, i+1, i)
	}
	if b.Len() < 10000 || b.Len() > searchBudget {
		t.Fatal("the test needs a search that fits in its budget:", b.Len())
	}
	out, _, ok := shrink(result{cmd: "grep -rn res.send test", stdout: b.String()})
	if !ok || len(out) > b.Len()*3/4 || strings.Contains(out, "omitted") || strings.Contains(out, "tersa") {
		t.Fatalf("ok=%v %d→%d:\n%.600s", ok, b.Len(), len(out), out)
	}
	for i := 0; i < 260; i++ {
		if !strings.Contains(out, fmt.Sprintf("res.send(value%d)", i)) {
			t.Fatal("lost match", i)
		}
	}
}

// In a sandbox that can't write anywhere, only what is complete gets shorter:
// the lines that a cut leaves out could not be read again.
func TestHookWithoutAPlaceToSave(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs TMPDIR")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TERSA_HOME", file)
	t.Setenv("TMPDIR", file)
	if _, ok := hookResponse(hookEvent("make", many(600, "compiling the file number %d of a project that takes a while"), "", false)); ok {
		t.Error("lines were cut without a copy")
	}
	failed := many(300, "      ✔ does thing number %d of a very long list of things") + "\n  300 passing (2s)\n  1 failing\n\n  1) config\n       is off:\n\n      false !== true\n"
	r, ok := hookResponse(hookEvent("npm test", failed, "", false))
	if !ok {
		t.Fatal("a complete report doesn't need a copy")
	}
	out := r["hookSpecificOutput"].(map[string]any)["updatedToolOutput"].(map[string]any)["stdout"].(string)
	if !strings.HasPrefix(out, "Complete report") || !strings.Contains(out, "false !== true") || strings.Contains(out, "tersa") {
		t.Errorf("%s", out)
	}
}
