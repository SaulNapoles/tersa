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

func TestEditSettingsAddsAndRemovesHook(t *testing.T) {
	orig := []byte(`{
  "model": "opus",
  "hooks": {
    "PostToolUse": [
      {"matcher": "Edit", "hooks": [{"type": "command", "command": "prettier --write"}]}
    ]
  },
  "permissions": {"allow": ["Bash(git status)"]}
}`)
	out, err := editSettings(orig, "/Users/saul/.local/bin/tersa hook", true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Index(s, `"model"`) > strings.Index(s, `"hooks"`) {
		t.Error("key order changed")
	}
	for _, want := range []string{"prettier --write", `"/Users/saul/.local/bin/tersa hook"`, `"Bash(git status)"`, "mcp__tersa__show", "mcp__tersa__outline"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in\n%s", want, s)
		}
	}
	// idempotent
	again, _ := editSettings(out, "/Users/saul/.local/bin/tersa hook", true, true, false)
	if string(again) != s {
		t.Errorf("second install changed the file:\n%s", again)
	}
	// uninstall restores the user's own entries only
	back, err := editSettings(out, "/Users/saul/.local/bin/tersa hook", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(back, &m); err != nil {
		t.Fatal(err)
	}
	b := string(back)
	if strings.Contains(b, "tersa") || !strings.Contains(b, "prettier --write") || !strings.Contains(b, "Bash(git status)") {
		t.Fatalf("uninstall result:\n%s", b)
	}
}

func TestEditSettingsEmptyFile(t *testing.T) {
	out, err := editSettings(nil, hookCommand("/opt/tersa dir/tersa", "darwin"), true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `'/opt/tersa dir/tersa' hook`) {
		t.Fatalf("path with spaces must be quoted:\n%s", out)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
}

func TestEditSettingsRejectsBadJSON(t *testing.T) {
	if _, err := editSettings([]byte(`{"hooks": [}`), "/x/tersa hook", true, false, false); err == nil {
		t.Fatal("expected error on bad JSON")
	}
}

func TestHookCommandPerOS(t *testing.T) {
	cases := []struct{ self, goos, want string }{
		{"/Users/saul/.local/bin/tersa", "darwin", "/Users/saul/.local/bin/tersa hook"},
		{"/home/a b/tersa", "linux", "'/home/a b/tersa' hook"},
		{`C:\Users\saul\AppData\Local\Programs\tersa\tersa.exe`, "windows", "C:/Users/saul/AppData/Local/Programs/tersa/tersa.exe hook"},
		{`C:\Users\Saul Napoles\AppData\Local\Programs\tersa\tersa.exe`, "windows", "tersa hook"},
	}
	for _, c := range cases {
		if got := hookCommand(c.self, c.goos); got != c.want {
			t.Errorf("hookCommand(%q, %s) = %q, want %q", c.self, c.goos, got, c.want)
		}
	}
}

func TestEditSettingsKeepsForeignFields(t *testing.T) {
	orig := []byte(`{"hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"notify","async":true}]}]}}`)
	out, err := editSettings(orig, "tersa hook", true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), `"tersa hook"`); n != 1 {
		t.Errorf("want our hook once, got %d:\n%s", n, out)
	}
	if !strings.Contains(string(out), `"async": true`) {
		t.Errorf("lost a field of another tool's hook:\n%s", out)
	}
	back, _ := editSettings(out, "tersa hook", false, false, true)
	if strings.Contains(string(back), "tersa") || !strings.Contains(string(back), "notify") {
		t.Errorf("uninstall: %s", back)
	}
}

// Uninstalling must reach agents that are gone, or that were set up by name,
// and leave nothing of tersa behind.
func TestUninstall(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA"} {
		t.Setenv(v, home)
	}
	for _, v := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(v, "")
	}
	saved := t.TempDir() // never the outputs of who runs the tests
	t.Setenv("TERSA_HOME", saved)
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, home)
	}
	t.Setenv("PATH", t.TempDir())
	settings := filepath.Join(claudeDir(), "settings.json")
	if err := writeSettings(settings, nil, []byte(`{"model":"mine"}`)); err != nil {
		t.Fatal(err)
	}
	run := func(o installOpts) string {
		t.Helper()
		var err error
		out := capture(t, func() { err = install(o) })
		if err != nil {
			t.Fatal(err, out)
		}
		return out
	}
	run(installOpts{Agent: "all", Wrap: true})
	if !wrapperNeeded() || !sameFile(wrapperPath(), selfPath()) {
		t.Error("tersa-wrap was not created")
	}
	id := saveOutput("npm test", []string{"token=secret"})
	run(installOpts{Agent: "claude", Remove: true})
	if _, _, err := loadOutput(id); err != nil {
		t.Error("the other agents still need the saved outputs")
	}
	if out := run(installOpts{Remove: true, DryRun: true}); !strings.Contains(out, "would delete 1 saved output\n") {
		t.Errorf("--dry-run says:\n%s", out)
	}
	if _, _, err := loadOutput(id); err != nil {
		t.Error("--dry-run deleted the output")
	}
	if !sameFile(wrapperPath(), selfPath()) {
		t.Error("the other agents still need tersa-wrap")
	}
	out := run(installOpts{Remove: true})
	if _, _, err := loadOutput(id); err == nil || !strings.Contains(out, "deleted 1 saved output\n") {
		t.Errorf("the saved output is still there:\n%s", out)
	}
	if fileExists(saved) {
		t.Error("the empty folder is still there")
	}
	if !strings.Contains(out, "Cursor:\n· deleted") || strings.Contains(out, "load it") {
		t.Errorf("got:\n%s", out)
	}
	for _, a := range agentList() {
		if data, err := os.ReadFile(a.file()); a.id != "claude" && err == nil {
			t.Errorf("%s: left %s", a.id, data)
		}
	}
	if data, _ := os.ReadFile(settings); strings.Join(strings.Fields(string(data)), "") != `{"model":"mine"}` {
		t.Errorf("settings: %s", data)
	}
	if link := wrapperPath(); fileExists(link) {
		if runtime.GOOS != "windows" || !strings.Contains(out, link+" is still there") {
			t.Errorf("tersa-wrap is still there, and it says:\n%s", out)
		}
		if err := os.Rename(link, link+".old"); err != nil { // the other tests expect none
			t.Error(err)
		}
	}
	run(installOpts{Remove: true}) // again: nothing to do is not an error
}

func TestInstallWrap(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	file := filepath.Join(claudeDir(), "settings.json")
	mine := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"mine"}]}]}}`
	if err := os.WriteFile(file, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	a, _ := findAgent("claude")
	for i, step := range []struct {
		o    installOpts
		want bool
	}{
		{installOpts{}, false},
		{installOpts{Wrap: true}, true},
		{installOpts{}, true}, // a plain install keeps it
		{installOpts{NoWrap: true}, false},
		{installOpts{Wrap: true}, true},
		{installOpts{Remove: true}, false},
	} {
		if _, err := installAgent(a, step.o); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(file)
		if hasWrap(data) != step.want || !strings.Contains(string(data), `"mine"`) || strings.Count(string(data), "hook before") > 1 {
			t.Fatalf("step %d:\n%s", i, data)
		}
	}
	if data, _ := os.ReadFile(file); strings.Contains(string(data), "tersa") {
		t.Errorf("after uninstall:\n%s", data)
	}
}

func TestSettingsThatAreNotWhole(t *testing.T) {
	for _, bad := range []string{`{"model": "opus"`, `{"model": "opus"} {"env": {}}`, `{"model": "opus"}, "env": {}}`} {
		if out, err := editSettings([]byte(bad), "/x/tersa hook", true, false, false); err == nil {
			t.Errorf("%s was accepted, and becomes %s", bad, out)
		}
	}
}

func TestOnlyOurHooksAreOurs(t *testing.T) {
	for cmd, want := range map[string]bool{
		"tersa hook": true, "/a/tersa hook before": true, "'/a b/tersa' hook": true, "C:/a/tersa.exe hook codex": true,
		"/a/tersa-darwin-arm64 hook": true, `"C:\a b\tersa.exe" hook gemini`: true,
		"/Users/tersa/bin/rtk hook claude": false, "/src/tersa/lint.sh hook": false, "/a/nottersa hook": false,
	} {
		if isOurs(cmd) != want {
			t.Errorf("%s: %v", cmd, !want)
		}
	}
}

// A computer that stops halfway must not leave half a settings file.
func TestWriteSettingsReplacesTheFile(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "dotfiles", "settings.json"), filepath.Join(dir, "settings.json")
	put(t, real, "{}\n", 0o640)
	file := link
	if os.Symlink(real, link) != nil { // Windows, without permission for links
		file = real
	}
	before, _ := os.Stat(real)
	os.SameFile(before, before) // on Windows, this is when it reads which file it is
	if err := writeSettings(file, []byte("{}\n"), []byte(`{"a": 1}`)); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(real)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("it was written in place")
	}
	if before.Mode() != after.Mode() {
		t.Errorf("mode %v, it was %v", after.Mode(), before.Mode())
	}
	if data, _ := os.ReadFile(file); string(data) != `{"a": 1}` {
		t.Errorf("it says %q", data)
	}
	if st, _ := os.Lstat(link); file == link && st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is gone")
	}
	if ents, _ := os.ReadDir(filepath.Dir(real)); len(ents) != 1 && file == link {
		t.Errorf("files left behind: %v", ents)
	}
}

// Only what tersa saved goes: TERSA_HOME can be a folder with other files.
func TestDeleteSaved(t *testing.T) {
	home, temp := t.TempDir(), t.TempDir()
	t.Setenv("TERSA_HOME", home)
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, temp)
	}
	const dead = 1 << 30 // no system has a process with this number
	put := func(names ...string) (paths []string) {
		for _, p := range names {
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}
		return paths
	}
	ours := put(filepath.Join(storeDir(), "0123abcd.log"), filepath.Join(tempStoreDir(), "89abcdef.log"), seenFile("codex"),
		filepath.Join(sessionsDir(), fmt.Sprintf("%d-0123abcd.env", dead)))
	others := put(usageFile(), filepath.Join(home, "notes.txt"), filepath.Join(storeDir(), "server.log"),
		filepath.Join(sessionsDir(), "work.env"), filepath.Join(sessionsDir(), fmt.Sprintf("%d-0123abcd.env", os.Getpid())))
	if n, err := deleteSaved(true); n != 2 || err != nil || !fileExists(ours[0]) {
		t.Errorf("only counting: %d, %v", n, err)
	}
	if n, err := deleteSaved(false); n != 2 || err != nil {
		t.Errorf("deleted %d, %v", n, err)
	}
	for _, f := range ours {
		if fileExists(f) {
			t.Errorf("%s is still there", f)
		}
	}
	for _, f := range others {
		if !fileExists(f) {
			t.Errorf("%s is gone", f)
		}
	}
	if fileExists(tempStoreDir()) {
		t.Error("the empty folder in temp is still there")
	}
}
