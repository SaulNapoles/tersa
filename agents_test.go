package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// answer runs an agent's hook the way the agent does: JSON in, JSON out.
func answer(t *testing.T, id string, event any) map[string]any {
	t.Helper()
	var out bytes.Buffer
	in := append([]byte("\ufeff"), mustJSON(t, event)...) // Cursor on Windows sends a BOM
	runHook(id, bytes.NewReader(in), &out)
	if out.Len() == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("%s: not JSON: %s", id, out.String())
	}
	return m
}

func TestAntigravityHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	ev := func(cmd, result string) map[string]any {
		return map[string]any{"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": cmd}}, "result": result, "error": "", "cwd": t.TempDir()}
	}
	head := "Command exited with code 1.\n\nCommand output:\n"
	got, _ := answer(t, "antigravity", ev("npm test", head+bigLog()+"src/a.go:3: error: needle\n"))["overwriteResult"].(string)
	if !strings.HasPrefix(got, head) || !strings.Contains(got, "needle") || len(got) > 4500 {
		t.Fatalf("len %d:\n%s", len(got), got)
	}
	for _, e := range []any{ev("npm test", head+"short\n"), ev("cat main.go", head+bigLog()), map[string]any{"toolCall": map[string]any{"name": "read_file"}, "result": bigLog()}} {
		if m := answer(t, "antigravity", e); m == nil || len(m) != 0 {
			t.Errorf("want {} to leave the result alone, got %v", m)
		}
	}
}

// Antigravity passes the start and the end of a long output, and the file with
// all of it, inside the folder of the conversation.
func TestAntigravityLongOutput(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	folder := t.TempDir()
	file := filepath.Join(folder, ".system_generated", "steps", "2", "output.txt")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	head := "Command exited with code 3.\n\nCommand output:\n"
	middle := strings.Replace(bigLog(), "number 1500 passes", "number 1500\r\nsrc/a.go:3: error: needle", 1)
	if err := os.WriteFile(file, []byte(head+middle), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.ToSlash(file)
	if runtime.GOOS == "windows" {
		link = "/" + link
	}
	ev := map[string]any{
		"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "make"}}, "cwd": folder, "artifactDirectoryPath": folder,
		"result": "The tool's output was truncated due to being too long. You can find the full output in a file at file://" + link + ".\n\nHere is a preview with the middle of the output truncated:\n" + head + "start\n...\nend\n",
	}
	got, _ := answer(t, "antigravity", ev)["overwriteResult"].(string)
	if !strings.HasPrefix(got, head) || !strings.Contains(got, "needle") || strings.Contains(got, "truncated") || len(got) > 4600 {
		t.Fatalf("len %d:\n%s", len(got), got)
	}
	ev["artifactDirectoryPath"] = t.TempDir()
	if m := answer(t, "antigravity", ev); len(m) != 0 {
		t.Error("a file from somewhere else must not be read")
	}
}

// What takes more than ten seconds goes to the background in Antigravity, and
// its output arrives in a message that hooks don't see: tests are wrapped.
func TestAntigravityWrapsTests(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	if runtime.GOOS == "windows" && strings.ContainsAny(selfCommand(), " '") {
		t.Skip("the path of the test program has spaces")
	}
	fakes(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	before := func(cmd string, daemon bool) string {
		m := answer(t, "antigravity", map[string]any{"hookEventName": "PreToolUse", "cwd": "/x",
			"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": cmd, "WaitMsBeforeAsync": 5000, "IsDaemon": daemon}}})
		if m == nil || m["decision"] != nil {
			t.Fatalf("%q: %v", cmd, m)
		}
		changed, _ := m["overwrite"].(map[string]any)
		if len(changed) > 1 {
			t.Errorf("%q changes more than the command: %v", cmd, changed)
		}
		got, _ := changed["CommandLine"].(string)
		return got
	}
	wrapped := selfCommand() + " wrap "
	if got := before("cd web && npm test", false); got != "cd web && "+wrapped+"npm test" {
		t.Errorf("%q", got)
	}
	for _, cmd := range []string{"ls -la", "git log", "npm test | tail -5", "python3 app.py"} { // for the other hook, or for nobody
		if got := before(cmd, false); got != "" {
			t.Errorf("%q became %q", cmd, got)
		}
	}
	if got := before("npm test", true); got != "" {
		t.Errorf("a daemon became %q", got)
	}
	rules := func(file, text string) {
		file = filepath.Join(home, ".gemini", filepath.FromSlash(file))
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rules("antigravity-cli/settings.json", `{"permissions":{"allow":["command(npm test)","read_file(/go/make)"],"ask":["command(*)"]}}`)
	rules("config/projects/p.json", `{"permissionGrants":{"deny":["command(go test)"]}}`)
	if before("npm test", false) != "" || before("go test ./...", false) != "" || before("make", false) == "" {
		t.Error("rules about npm and go must keep working, and no other counts")
	}
	rules("config/config.json", `{"permissions":{"allow":["command(tersa-wrap)"]}}`)
	if before("npm test", false) == "" || before("go test ./...", false) != "" {
		t.Error("tersa-wrap is allowed, and go is still limited")
	}
	running := "Tool is running as a background task with task id: 1/task-2\nTask logs are available at: file:///x/task-2.log\nLog output:\n" + bigLog()
	if m := answer(t, "antigravity", map[string]any{"hookEventName": "PostToolUse", "toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "make"}}, "result": running}); m == nil || len(m) != 0 {
		t.Errorf("a command that is still running: %v", m)
	}
}

// Copilot CLI passes the first 500 characters and the file with all of it.
func TestCopilotLongOutput(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	tail := "\n<shellId: 0 completed with exit code 3>"
	for _, name := range []string{"copilot-tool-output-1798068070263-jqnj4x.txt", "1798068351081-copilot-tool-output-26946-d8839996.txt", "secrets.txt"} {
		file := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(file, []byte(bigLog()+"src/a.go:3: error: needle\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		m := answer(t, "copilot", map[string]any{"toolName": "bash", "toolArgs": map[string]any{"command": "make"}, "cwd": "/x", "toolResult": map[string]any{"resultType": "success",
			"textResultForLlm": "Output too large to read at once (48.3 KB). Saved to: " + file + "\nConsider using tools like grep\n\nPreview (first 500 chars):\nline 0" + tail}})
		r, _ := m["modifiedResult"].(map[string]any)
		text, _ := r["textResultForLlm"].(string)
		if name == "secrets.txt" {
			if m != nil {
				t.Error("not a file of Copilot")
			}
		} else if !strings.Contains(text, "needle") || !strings.HasSuffix(text, tail) || strings.Contains(text, "too large") || len(text) > 4600 {
			t.Fatalf("len %d:\n%s", len(text), text)
		}
	}
}

func TestCopilotHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	tail := "\n<exited with exit code 0>"
	for _, args := range []any{map[string]any{"command": "npm test"}, `{"command":"npm test"}`} {
		m := answer(t, "copilot", map[string]any{"toolName": "bash", "toolArgs": args, "cwd": "/x", "toolResult": map[string]any{"resultType": "success", "textResultForLlm": bigLog() + tail}})
		r, _ := m["modifiedResult"].(map[string]any)
		text, _ := r["textResultForLlm"].(string)
		if r["resultType"] != "success" || !strings.HasSuffix(text, tail) || !strings.Contains(text, "3000 passed") || len(text) > 4600 {
			t.Fatalf("%v", m)
		}
	}
	// what failed must not come back as a success
	m := answer(t, "copilot", map[string]any{"toolName": "bash", "toolArgs": map[string]any{"command": "npm test"}, "cwd": "/x", "toolResult": map[string]any{"resultType": "failure", "textResultForLlm": bigLog() + tail}})
	if r, _ := m["modifiedResult"].(map[string]any); r["resultType"] != "failure" {
		t.Errorf("a failure became %v", r["resultType"])
	}
	// a command that takes long goes on in the background: read_bash gets the rest
	for _, tail := range []string{"\n<command with shellId: 0 is still running after 10 seconds. The command is still running.>", "\n<shellId: 0 completed with exit code 1>"} {
		m := answer(t, "copilot", map[string]any{"toolName": "read_bash", "toolArgs": map[string]any{"shellId": "0", "delay": 30}, "cwd": "/x", "toolResult": map[string]any{"resultType": "success", "textResultForLlm": bigLog() + tail}})
		r, _ := m["modifiedResult"].(map[string]any)
		if text, _ := r["textResultForLlm"].(string); !strings.HasSuffix(text, tail) || !strings.Contains(text, "3000 passed") || len(text) > 4700 {
			t.Errorf("read_bash: %v", m)
		}
	}
	if m := answer(t, "copilot", map[string]any{"toolName": "view", "toolArgs": map[string]any{}, "toolResult": map[string]any{"textResultForLlm": bigLog()}}); m != nil {
		t.Error("only shell results")
	}
}

// OpenCode passes the end of a long output and the file with all of it.
func TestOpencodeHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	full := filepath.Join(t.TempDir(), "tool_1")
	if err := os.WriteFile(full, []byte("THE START\nsrc/a.go:3: error: needle\n"+bigLog()), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := map[string]any{"command": "npm test", "output": "...output truncated...\n" + bigLog()[1000:], "full": full, "exit": 2}
	got, _ := answer(t, "opencode", ev)["output"].(string)
	for _, want := range []string{"THE START", "needle", "3000 passed", "[exit code 2]"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	ev["full"] = full + ".gone"
	if m := answer(t, "opencode", ev); m != nil {
		t.Error("must not pass a part as if it was everything")
	}
}

func TestHooksThatRewriteTheCommand(t *testing.T) {
	if runtime.GOOS == "windows" && strings.ContainsAny(selfCommand(), " '") {
		t.Skip("the path of the test program has spaces")
	}
	fakes(t)
	want := selfCommand() + " wrap npm test"
	in := func(tool string) map[string]any {
		return map[string]any{"tool_name": tool, "tool_input": map[string]any{"command": "npm test", "working_directory": "/p"}}
	}
	codex := answer(t, "codex", in("Bash"))["hookSpecificOutput"].(map[string]any)
	if codex["permissionDecision"] != "allow" || codex["updatedInput"].(map[string]any)["command"] != want {
		t.Errorf("codex: %v", codex)
	}
	gemini := answer(t, "gemini", in("run_shell_command"))["hookSpecificOutput"].(map[string]any)
	if gemini["tool_input"].(map[string]any)["command"] != want {
		t.Errorf("gemini: %v", gemini)
	}
	cursor := answer(t, "cursor", in("Shell"))
	ui := cursor["updated_input"].(map[string]any)
	if cursor["permission"] != nil || ui["command"] != want || ui["working_directory"] != "/p" {
		t.Errorf("cursor: %v", cursor)
	}
	for id, tool := range map[string]string{"codex": "apply_patch", "gemini": "read_file", "cursor": "Read"} {
		if m := answer(t, id, in(tool)); len(m) != 0 {
			t.Errorf("%s: changed another tool: %v", id, m)
		}
	}
}

// The rules that the user has in each agent name the command as it was.
func TestRulesOfOtherAgents(t *testing.T) {
	if runtime.GOOS == "windows" && strings.ContainsAny(selfCommand(), " '") {
		t.Skip("the path of the test program has spaces")
	}
	project := fakes(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	write := func(path, text string) {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	changes := func(id, tool, cmd string) bool {
		return len(answer(t, id, map[string]any{"tool_name": tool, "cwd": filepath.Join(project, "web"), "tool_input": map[string]any{"command": cmd}})) > 0
	}
	if !changes("codex", "Bash", "npm test") || !changes("cursor", "Shell", "npm test") {
		t.Fatal("no rules yet")
	}
	write(filepath.Join(home, ".codex", "rules", "default.rules"), `prefix_rule(pattern=["npm", "test"], decision="allow")`)
	write(filepath.Join(project, ".cursor", "cli.json"), `{"permissions":{"allow":["Shell(npm)"],"deny":[]}}`)
	if changes("codex", "Bash", "npm test") || changes("cursor", "Shell", "npm test") {
		t.Error("a rule about npm must keep working")
	}
	if !changes("codex", "Bash", "go test ./...") || !changes("cursor", "Shell", "go test ./...") {
		t.Error("no rule mentions go")
	}
	if !changes("codex", "Bash", "go list ./...") {
		t.Error("Codex doesn't ask by default")
	}
	// Gemini CLI applies its rules to the new command
	gemini := func(cmd string) bool { return changes("gemini", "run_shell_command", cmd) }
	if !gemini("npm test") || !gemini("go test ./...") {
		t.Error("gemini: no rules yet")
	}
	policies := filepath.Join(home, ".gemini", "policies")
	write(filepath.Join(policies, "a.toml"), "[[rule]]\ntoolName = \"run_shell_command\"\ncommandPrefix = [\"npm\"]\ndecision = \"allow\"\npriority = 100\n")
	write(filepath.Join(project, ".gemini", "settings.json"), `{"tools":{"exclude":["run_shell_command(go test)","write_file"]}}`)
	if gemini("npm test") || gemini("go test ./...") || !gemini("make") {
		t.Error("gemini: rules about npm and go must keep working")
	}
	write(filepath.Join(policies, "b.toml"), "[[rule]]\ntoolName = \"run_shell_command\"\ncommandPrefix = \"tersa-wrap\"\ndecision = \"allow\"\npriority = 100\n")
	if !gemini("npm test") || gemini("go test ./...") {
		t.Error("gemini: tersa-wrap is allowed, and go is still limited")
	}
	quoted := "'" + project + "'"
	for _, config := range []string{"model = \"x\"\napproval_policy = \"untrusted\"\n", "[projects." + quoted + "]\ntrust_level = \"untrusted\"\n"} {
		write(filepath.Join(home, ".codex", "config.toml"), config)
		if changes("codex", "Bash", "go list ./...") || !changes("codex", "Bash", "go test ./...") {
			t.Errorf("Codex asks for tersa and not for a listing with\n%s", config)
		}
	}
}

func TestDoctorSaysWhenAHookRan(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	a, _ := findAgent("codex")
	if got := lastRun(a); !strings.Contains(got, "not run yet") || !strings.Contains(got, "/hooks") {
		t.Error(got)
	}
	answer(t, "codex", map[string]any{"tool_name": "Bash"})
	if got := lastRun(a); got != "it ran just now" {
		t.Error(got)
	}
	old := time.Now().Add(-5 * time.Hour)
	_ = os.Chtimes(seenFile("codex"), old, old)
	if got := lastRun(a); got != "it last ran 5 hours ago" {
		t.Error(got)
	}
	answer(t, "codex", map[string]any{"tool_name": "Bash"})
	if got := lastRun(a); got != "it ran just now" {
		t.Error(got)
	}
}

func TestClaudeBefore(t *testing.T) {
	cfg, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", cfg) // none of the user's functions
	t.Setenv("USERPROFILE", cfg)
	fakes(t)
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	ask := func(mode, cmd string) bool {
		return answer(t, "before", map[string]any{"tool_name": "Bash", "permission_mode": mode, "cwd": project, "tool_input": map[string]any{"command": cmd, "description": "d"}}) != nil
	}
	if !ask("auto", "npm test") || !ask("bypassPermissions", "npm test") {
		t.Error("should wrap where Claude Code doesn't ask for each command")
	}
	if ask("default", "npm test") || ask("acceptEdits", "npm test") || ask("plan", "npm test") {
		t.Error("a changed command would not match the user's rules: more questions")
	}
	if ask("auto", "cat main.go") {
		t.Error("not a noisy command")
	}
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	rules := []byte(`{"permissions":{"deny":["Bash(npm install *)"]}}`)
	if err := os.WriteFile(filepath.Join(project, ".claude", "settings.json"), rules, 0o600); err != nil {
		t.Fatal(err)
	}
	if ask("auto", "npm install x") || ask("auto", "cd a && npm test") {
		t.Error("a rule about npm must keep working")
	}
	if !ask("auto", "go test ./...") {
		t.Error("no rule mentions go")
	}
	rules = []byte(`{"permissions":{"defaultMode":"auto","allow":["Bash(npm test:*)","WebFetch(domain:go.dev)"]}}`)
	if err := os.WriteFile(filepath.Join(project, ".claude", "settings.json"), rules, 0o600); err != nil {
		t.Fatal(err)
	}
	if ask("auto", "npm test") || !ask("bypassPermissions", "npm test") || !ask("auto", "go test ./...") {
		t.Error("a rule that allows npm only matters when something else can ask")
	}
	// Claude Code brings its own grep and find as functions, and copies the user's
	_ = os.MkdirAll(filepath.Join(cfg, "shell-snapshots"), 0o755)
	if err := os.WriteFile(filepath.Join(cfg, "shell-snapshots", "snapshot-zsh-1.sh"), []byte("go () {\n\tcommand go \"$@\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ask("auto", "go test ./...") || !ask("auto", "make") {
		t.Error("tersa can't run a function of the shell")
	}
}

// A folder that is there proves nothing: a test or another tool can leave it.
func TestFindsAgentsThatAreThere(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA"} {
		t.Setenv(v, home)
	}
	for _, v := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(v, "")
	}
	t.Setenv("PATH", t.TempDir())
	found := func() string {
		picked, _ := pickAgents("", false)
		var ids []string
		for _, a := range picked {
			if !hasApp(map[string]string{"codex": "Codex", "cursor": "Cursor", "antigravity": "Antigravity"}[a.id]) { // really installed here
				ids = append(ids, a.id)
			}
		}
		return strings.Join(ids, " ")
	}
	put := func(files ...string) {
		for _, f := range files {
			p := filepath.Join(home, filepath.FromSlash(f))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte("{}"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, d := range []string{".claude/projects", ".codex/tmp/arg0", ".codex/sessions", ".cursor/extensions", ".gemini/antigravity", ".gemini/history", ".copilot/session-state", ".config/opencode"} {
		_ = os.MkdirAll(filepath.Join(home, filepath.FromSlash(d)), 0o755)
	}
	// what tersa and tools like it write in the folder of each agent
	put(".claude/settings.json", ".claude/CLAUDE.md", ".codex/hooks.json", ".codex/AGENTS.md", ".cursor/hooks.json", ".gemini/settings.json", ".gemini/config/hooks.json", ".copilot/hooks/tersa.json", ".config/opencode/plugins/tersa.js")
	if got := found(); got != "" {
		t.Errorf("nobody uses these agents here, but found: %s", got)
	}
	put(".claude/projects/x/1.jsonl", ".codex/config.toml", ".cursor/cli-config.json", ".gemini/projects.json", ".gemini/antigravity-cli/installation_id", ".copilot/config.json", ".config/opencode/opencode.json")
	if got := found(); got != strings.Join(agentIDs(), " ") {
		t.Errorf("found only: %s", got)
	}
	if runtime.GOOS != "windows" {
		other := t.TempDir()
		t.Setenv("HOME", other)
		home = other
		put(".local/bin/agy", ".opencode/bin/opencode")
		if got := found(); got != "antigravity opencode" {
			t.Errorf("by its program: %q", got)
		}
	}
}

func TestInstallEveryAgent(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(v, home)
	}
	for _, v := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, "")
	}
	t.Setenv("PATH", t.TempDir()) // no claude command: installMCP must not run for real
	// what the user already had
	mine := map[string]string{
		"codex":       `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"mine"}]}]}}`,
		"antigravity": `{"mine":{"PostToolUse":[]}}`,
		"cursor":      `{"version":1,"hooks":{"preToolUse":[{"command":"mine"}],"stop":[{"command":"mine"}]}}`,
		"gemini":      `{"theme":"mine","hooks":{"BeforeTool":[{"matcher":"x","hooks":[{"type":"command","command":"mine"}]}]}}`,
	}
	for _, a := range agentList() {
		if a.id == "claude" {
			continue
		}
		if mine[a.id] != "" {
			_ = os.MkdirAll(filepath.Dir(a.file()), 0o755)
			if err := os.WriteFile(a.file(), []byte(mine[a.id]), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if !strings.HasPrefix(a.file(), home) {
			t.Fatalf("%s writes outside of the test folder: %s", a.id, a.file())
		}
		for round := 0; round < 2; round++ { // the second one must change nothing
			changed, err := installAgent(a, installOpts{})
			if err != nil || changed != (round == 0) {
				t.Fatalf("%s round %d: changed %v, %v", a.id, round, changed, err)
			}
		}
		data, _ := os.ReadFile(a.file())
		if !hasOurHook(a, data) {
			t.Errorf("%s: doctor doesn't see the hook in\n%s", a.id, data)
		}
		if mine[a.id] != "" && !strings.Contains(string(data), "mine") {
			t.Errorf("%s: lost the user's settings:\n%s", a.id, data)
		}
		if a.id != "opencode" && !json.Valid(data) {
			t.Errorf("%s: invalid JSON:\n%s", a.id, data)
		}
		if _, err := installAgent(a, installOpts{Remove: true}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(a.file())
		if a.own {
			if err == nil {
				t.Errorf("%s: the file is still there", a.id)
			}
		} else if strings.Contains(string(data), "tersa") || !strings.Contains(string(data), "mine") {
			t.Errorf("%s: after uninstall:\n%s", a.id, data)
		}
	}
}

func TestInstallLeavesUnreadableFilesAlone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	a, _ := findAgent("gemini")
	_ = os.MkdirAll(filepath.Dir(a.file()), 0o755)
	withComment := []byte("{\n  // my comment\n  \"theme\": \"x\"\n}")
	_ = os.WriteFile(a.file(), withComment, 0o600)
	if _, err := installAgent(a, installOpts{}); err == nil {
		t.Error("expected an error")
	}
	if data, _ := os.ReadFile(a.file()); !bytes.Equal(data, withComment) {
		t.Errorf("the file changed:\n%s", data)
	}
}

func TestPickAgents(t *testing.T) {
	if got, err := pickAgents("codex, Antigravity", false); err != nil || len(got) != 2 || got[1].id != "antigravity" {
		t.Errorf("%v %v", got, err)
	}
	if got, _ := pickAgents("all", false); len(got) != len(agentList()) {
		t.Errorf("all: %d", len(got))
	}
	for _, bad := range []string{"emacs", "before"} {
		if _, err := pickAgents(bad, false); err == nil {
			t.Errorf("%s: expected an error", bad)
		}
	}
}

func TestDoctor(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_CONFIG_HOME", "TERSA_HOME"} {
		t.Setenv(v, home)
	}
	write := func(program string) {
		text := string(mustJSON(t, map[string]any{"hooks": map[string]any{"PostToolUse": []any{map[string]any{"matcher": "Bash", "hooks": []any{map[string]any{"type": "command", "command": shellQuote(filepath.ToSlash(program)) + " hook"}}}}}}))
		if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string, problems int) {
		t.Helper()
		n := 0
		if out := capture(t, func() { n = doctor() }); !strings.Contains(out, want) || n != problems {
			t.Errorf("%d problems, want %d and %q:\n%s", n, problems, want, out)
		}
	}
	check("no agent uses tersa yet", 1)
	write(filepath.Join(home, "gone", "tersa"))
	check("points to a tersa that is not there", 2)
	program := filepath.Join(home, "it's here", "tersa")
	if runtime.GOOS == "windows" {
		program = filepath.Join(home, "tersa.exe")
	}
	_ = os.MkdirAll(filepath.Dir(program), 0o700)
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(program)
	check("it has not run yet", 0)
}
