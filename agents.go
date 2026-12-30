package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// agent is a coding agent that tersa can plug into through its hooks.
type agent struct {
	id, name string
	// file is the settings file tersa edits, or the file it writes when own is true.
	file func() string
	own  bool
	// edit returns the new content of file, with or without tersa in it.
	edit func(data []byte, remove bool) ([]byte, error)
	// found says if the agent seems to be on this computer.
	found func() bool
	// hook answers one event; nothing is what to print to leave things as they are.
	hook    func(data []byte) (map[string]any, bool)
	nothing string
	// how says what tersa does there; note is what the user has to do next.
	how, note string
}

const (
	howAfter  = "shortens results after the command runs"
	howBefore = "wraps long test, build, install and listing commands"
	howBoth   = "shortens results after the command runs, and wraps tests and builds before"
)

func agentList() []agent {
	return []agent{
		{
			id: "claude", name: "Claude Code", how: howAfter,
			file: func() string { return filepath.Join(claudeDir(), "settings.json") },
			found: func() bool {
				return hasProgram("claude") || fileExists(homePath(".claude.json")) || holds(claudeDir(), ".claude.json", "projects")
			},
			edit: func(data []byte, remove bool) ([]byte, error) {
				return editSettings(data, agentCommand(""), !remove, false, remove)
			},
		},
		{
			id: "codex", name: "Codex", how: howBefore, hook: codexHook,
			note: "Codex skips new hooks until you trust them: open Codex, type /hooks and trust tersa.",
			file: func() string { return filepath.Join(codexDir(), "hooks.json") },
			found: func() bool {
				return hasProgram("codex") || hasApp("Codex") || holds(codexDir(), "config.toml", "auth.json", "sessions")
			},
			edit: func(data []byte, remove bool) ([]byte, error) {
				return editHookGroups(data, "PreToolUse", "Bash", agentCommand("codex"), 10, remove)
			},
		},
		{
			id: "antigravity", name: "Google Antigravity", how: howBoth, hook: antigravityHook, nothing: "{}",
			note: "Needs Antigravity App 2.38 or CLI 1.5.22, or later.",
			file: func() string { return filepath.Join(homePath(".gemini"), "config", "hooks.json") },
			found: func() bool {
				for _, d := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
					if holds(filepath.Join(homePath(".gemini"), d), "installation_id", "conversations", "brain") {
						return true
					}
				}
				return hasProgram("agy") || hasProgram("antigravity") || hasApp("Antigravity")
			},
			edit: editAntigravity,
		},
		{
			id: "cursor", name: "Cursor", how: howBefore, hook: cursorHook, nothing: "{}",
			file: func() string { return filepath.Join(homePath(".cursor"), "hooks.json") },
			found: func() bool {
				return hasProgram("cursor-agent") || hasProgram("cursor") || hasApp("Cursor") ||
					holds(homePath(".cursor"), "cli-config.json", "argv.json", "extensions", "projects")
			},
			edit: editCursor,
		},
		{
			id: "gemini", name: "Gemini CLI", how: howBefore, hook: geminiHook, nothing: "{}",
			file: func() string { return filepath.Join(homePath(".gemini"), "settings.json") },
			found: func() bool {
				return hasProgram("gemini") || holds(homePath(".gemini"), "oauth_creds.json", "google_accounts.json", "projects.json", "history")
			},
			edit: func(data []byte, remove bool) ([]byte, error) { // its timeouts are in milliseconds
				return editHookGroups(data, "BeforeTool", "run_shell_command", agentCommand("gemini"), 10000, remove)
			},
		},
		{
			id: "copilot", name: "GitHub Copilot CLI", how: howAfter, hook: copilotHook, own: true,
			file:  func() string { return filepath.Join(copilotDir(), "hooks", "tersa.json") },
			found: func() bool { return hasProgram("copilot") || holds(copilotDir(), "config.json", "session-state") },
			edit:  copilotFile,
		},
		{
			id: "opencode", name: "OpenCode", how: howAfter, hook: opencodeHook, own: true,
			file: func() string { return filepath.Join(opencodeDir(), "plugins", "tersa.js") },
			found: func() bool {
				data := filepath.Join(envOr("XDG_DATA_HOME", homePath(filepath.Join(".local", "share"))), "opencode")
				return hasProgram("opencode") || holds(opencodeDir(), "opencode.json", "opencode.jsonc") || holds(data, "auth.json", "opencode.db", "storage")
			},
			edit: opencodeFile,
		},
	}
}

func findAgent(id string) (agent, bool) {
	if id == "before" { // the second hook of Claude Code
		return agent{id: id, hook: claudeBefore}, true
	}
	for _, a := range agentList() {
		if a.id == id {
			return a, true
		}
	}
	return agent{}, false
}

func agentIDs() []string {
	var ids []string
	for _, a := range agentList() {
		ids = append(ids, a.id)
	}
	return ids
}

// pickAgents turns --agent into a list: names separated by commas, "all", or
// nothing for the agents found on this computer. To remove tersa, also those
// that are gone and still have it in their settings.
func pickAgents(spec string, remove bool) ([]agent, error) {
	var picked []agent
	if spec == "" || spec == "all" {
		for _, a := range agentList() {
			data, _ := os.ReadFile(a.file())
			if spec == "all" || a.found() || remove && hasOurHook(a, data) {
				picked = append(picked, a)
			}
		}
		if len(picked) == 0 && !remove {
			return nil, fmt.Errorf("no supported agent found; name it with --agent (%s)", strings.Join(agentIDs(), ", "))
		}
		return picked, nil
	}
	for _, id := range strings.Split(spec, ",") {
		a, ok := findAgent(strings.ToLower(strings.TrimSpace(id)))
		if !ok || a.file == nil {
			return nil, fmt.Errorf("unknown agent %q; use %s or all", id, strings.Join(agentIDs(), ", "))
		}
		picked = append(picked, a)
	}
	return picked, nil
}

func homePath(name string) string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, name)
}

func envOr(name, def string) string {
	if d := os.Getenv(name); d != "" {
		return d
	}
	return def
}

func codexDir() string   { return envOr("CODEX_HOME", homePath(".codex")) }
func copilotDir() string { return envOr("COPILOT_HOME", homePath(".copilot")) }
func opencodeDir() string {
	return filepath.Join(envOr("XDG_CONFIG_HOME", homePath(".config")), "opencode")
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// hasProgram: in the PATH, or where the agents' own installers put it.
func hasProgram(name string) bool {
	return hasCommand(name) || hasCommand(homePath(filepath.Join(".local", "bin", name))) || hasCommand(homePath(filepath.Join("."+name, "bin", name)))
}

func hasApp(name string) bool {
	switch runtime.GOOS {
	case "darwin":
		return isDir("/Applications/"+name+".app") || isDir(homePath("Applications/"+name+".app"))
	case "windows":
		return isDir(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", name))
	}
	return false
}

// holds says if dir has any of these files, or folders with something inside.
// The names are what the agent itself writes when it is used. The folder alone
// proves nothing: a test, another tool or an agent that is gone can leave it.
func holds(dir string, names ...string) bool {
	for _, n := range names {
		p := filepath.Join(dir, n)
		if fileExists(p) {
			return true
		}
		if inside, err := os.ReadDir(p); err == nil && len(inside) > 0 {
			return true
		}
	}
	return false
}

// agentCommand is the hook's command line for an agent ("" is Claude Code).
func agentCommand(id string) string {
	cmd := hookCommand(selfPath(), runtime.GOOS)
	if id != "" {
		cmd += " " + id
	}
	return cmd
}

// editHookGroups adds or removes tersa in the format Claude Code created and
// Codex and Gemini CLI share: hooks.EVENT[{matcher, hooks: [{type, command}]}].
func editHookGroups(data []byte, event, matcher, cmd string, timeout int, remove bool) ([]byte, error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, fmt.Errorf("could not read it as JSON: %v", err)
	}
	if err := setHookGroup(root, event, matcher, cmd, timeout, remove); err != nil {
		return nil, err
	}
	return root.bytes(), nil
}

func setHookGroup(root *ordered, event, matcher, cmd string, timeout int, remove bool) error {
	hooks, err := parseOrdered(root.vals["hooks"])
	if err != nil {
		return fmt.Errorf("hooks is not an object: %v", err)
	}
	var groups []json.RawMessage
	if raw, ok := hooks.vals[event]; ok {
		var all []json.RawMessage
		if err := json.Unmarshal(raw, &all); err != nil {
			return fmt.Errorf("hooks.%s is not a list: %v", event, err)
		}
		for _, g := range all {
			kept, err := withoutOurs(g)
			if err != nil {
				return fmt.Errorf("unexpected entry in hooks.%s; please edit it by hand", event)
			}
			if kept != nil {
				groups = append(groups, kept)
			}
		}
	}
	if !remove {
		g, _ := json.Marshal(hookGroup{Matcher: matcher, Hooks: []hookEntry{{Type: "command", Command: cmd, Timeout: timeout}}})
		groups = append(groups, g)
	}
	setOrDelete(hooks, event, groups)
	if len(hooks.keys) > 0 {
		_ = root.set("hooks", json.RawMessage(hooks.bytes()))
	} else {
		root.del("hooks")
	}
	return nil
}

func setOrDelete(o *ordered, key string, list []json.RawMessage) {
	if len(list) > 0 {
		_ = o.set(key, list)
	} else {
		o.del(key)
	}
}

// editAntigravity: hooks.json maps a name of our choice to its events.
func editAntigravity(data []byte, remove bool) ([]byte, error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, fmt.Errorf("could not read it as JSON: %v", err)
	}
	if remove {
		root.del("tersa")
	} else {
		hook := []hookGroup{{
			Matcher: "run_command",
			Hooks:   []hookEntry{{Type: "command", Command: agentCommand("antigravity"), Timeout: 10}},
		}}
		_ = root.set("tersa", map[string]any{"PreToolUse": hook, "PostToolUse": hook})
	}
	return root.bytes(), nil
}

// editCursor: {"version": 1, "hooks": {"preToolUse": [{command, matcher}]}}.
func editCursor(data []byte, remove bool) ([]byte, error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, fmt.Errorf("could not read it as JSON: %v", err)
	}
	if root.vals["version"] == nil {
		_ = root.set("version", 1)
	}
	hooks, err := parseOrdered(root.vals["hooks"])
	if err != nil {
		return nil, fmt.Errorf("hooks is not an object: %v", err)
	}
	var all, kept []json.RawMessage
	if raw, ok := hooks.vals["preToolUse"]; ok {
		if err := json.Unmarshal(raw, &all); err != nil {
			return nil, fmt.Errorf("hooks.preToolUse is not a list: %v", err)
		}
	}
	for _, e := range all {
		var h hookEntry
		if json.Unmarshal(e, &h) != nil || !isOurs(h.Command) {
			kept = append(kept, e)
		}
	}
	if !remove {
		e, _ := json.Marshal(map[string]any{"command": agentCommand("cursor"), "matcher": "Shell", "timeout": 10})
		kept = append(kept, e)
	}
	setOrDelete(hooks, "preToolUse", kept)
	_ = root.set("hooks", json.RawMessage(hooks.bytes()))
	return root.bytes(), nil
}

func copilotFile(_ []byte, remove bool) ([]byte, error) {
	if remove {
		return nil, nil
	}
	return json.MarshalIndent(map[string]any{"version": 1, "hooks": map[string]any{"postToolUse": []any{map[string]any{
		"type": "command", "matcher": copilotTools, "command": agentCommand("copilot"), "timeoutSec": 10,
	}}}}, "", "  ")
}

// opencodeFile is a plugin: OpenCode has no command hooks.
func opencodeFile(_ []byte, remove bool) ([]byte, error) {
	if remove {
		return nil, nil
	}
	self, _ := json.Marshal(selfPath())
	return []byte(`// Written by "tersa install". "tersa uninstall --agent opencode" removes it.
import { spawnSync } from "node:child_process"

const TERSA = ` + string(self) + `

export const Tersa = async () => ({
  "tool.execute.after": async (input, output) => {
    if (input.tool !== "bash" || typeof output?.output !== "string" || output.output.length < 2000) return
    try {
      const event = {
        command: input.args?.command,
        output: output.output,
        full: output.metadata?.outputPath,
        exit: output.metadata?.exit,
        cwd: input.args?.workdir ?? process.cwd(),
      }
      const r = spawnSync(TERSA, ["hook", "opencode"], { input: JSON.stringify(event), encoding: "utf8", timeout: 10000, maxBuffer: 1 << 26 })
      const text = r.status === 0 && r.stdout ? JSON.parse(r.stdout).output : ""
      if (text) output.output = text
    } catch {} // on any problem the result stays as it was
  },
})
`), nil
}

// claudeBefore is the optional PreToolUse hook. Claude Code can't replace the
// output of a command that fails, and cuts it in the middle, so test and build
// commands are wrapped before they run. Claude Code then checks its rules
// against the new command: to never add a question or dodge a rule, this only
// acts in modes that don't ask for each command, and never on a program that
// some rule mentions.
func claudeBefore(data []byte) (map[string]any, bool) {
	var e struct {
		Cwd       string         `json:"cwd"`
		Mode      string         `json:"permission_mode"`
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if json.Unmarshal(data, &e) != nil || e.ToolName != "Bash" {
		return nil, false
	}
	if bg, _ := e.ToolInput["run_in_background"].(bool); bg {
		return nil, false
	}
	always := os.Getenv("TERSA_WRAP") == "always"
	if !always && e.Mode != "auto" && e.Mode != "bypassPermissions" {
		return nil, false
	}
	cmd, _ := e.ToolInput["command"].(string)
	short, ok := rewriteCommand(cmd, rewriteOpts{goos: runtime.GOOS, after: true, skip: func(program string) bool {
		if !always {
			allowed, limited := claudeRules(e.Cwd)
			if mentions(limited, program) || e.Mode == "auto" && mentions(allowed, program) {
				return true
			}
		}
		return shellNames(filepath.Join(claudeDir(), "shell-snapshots"))(program)
	}})
	if !ok {
		return nil, false
	}
	e.ToolInput["command"] = short
	return map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse",
		"updatedInput":  e.ToolInput,
	}}, true
}

// claudeRules is the text of the permission rules about commands that apply in
// dir: the ones that allow, and the ones that deny or ask.
func claudeRules(dir string) (allowed, limited string) {
	files := []string{filepath.Join(claudeDir(), "settings.json")}
	for _, d := range []string{"/Library/Application Support/ClaudeCode", "/etc/claude-code", filepath.Join(os.Getenv("ProgramFiles"), "ClaudeCode")} {
		more, _ := filepath.Glob(filepath.Join(d, "managed-settings.d", "*.json"))
		files = append(append(files, filepath.Join(d, "managed-settings.json")), more...)
	}
	for _, d := range parents(dir) {
		files = append(files, filepath.Join(d, ".claude", "settings.json"), filepath.Join(d, ".claude", "settings.local.json"))
	}
	for _, f := range files {
		var s struct {
			Permissions map[string]json.RawMessage `json:"permissions"`
		}
		if data, err := os.ReadFile(f); err != nil || json.Unmarshal(data, &s) != nil {
			continue
		}
		for list, raw := range s.Permissions {
			var rules []string
			_ = json.Unmarshal(raw, &rules) // the mode and others are not lists
			for _, r := range rules {
				if !strings.HasPrefix(r, "Bash(") {
					continue
				}
				if list == "allow" {
					allowed += r + "\n"
				} else {
					limited += r + "\n"
				}
			}
		}
	}
	return allowed, limited
}

// parents is dir and the folders above it.
func parents(dir string) []string {
	var all []string
	for d := dir; d != ""; d = filepath.Dir(d) {
		all = append(all, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	return all
}

// ruled says if a program should run as it is, because the user has rules about
// it that would not recognize the new command. Someone who allows tersa-wrap
// too wants it in front of the programs that are allowed.
func ruled(allowed, limited string) func(program string) bool {
	free := mentions(allowed, wrapName)
	return func(program string) bool {
		return mentions(limited, program) || !free && mentions(allowed, program)
	}
}

// geminiRules returns the rules for shell commands in the user's settings and
// policies, and in the project's.
func geminiRules(dir string) (allowed, limited string) {
	system := "/etc/gemini-cli"
	switch runtime.GOOS {
	case "darwin":
		system = "/Library/Application Support/GeminiCli"
	case "windows":
		system = filepath.Join(envOr("ProgramData", `C:\ProgramData`), "gemini-cli")
	}
	for _, d := range append([]string{system, homePath(".gemini")}, geminiProjects(dir)...) {
		policies, _ := filepath.Glob(filepath.Join(d, "policies", "*.toml"))
		for _, f := range policies {
			text, _ := os.ReadFile(f)
			for _, rule := range strings.Split(string(text), "[[rule]]") {
				if m := decisionRe.FindStringSubmatch(rule); m != nil && m[1] == "allow" {
					allowed += rule + "\n"
				} else {
					limited += rule + "\n"
				}
			}
		}
		var s struct {
			Tools struct {
				Core, Allowed, Exclude []string
			}
			CoreTools, AllowedTools, ExcludeTools []string
		}
		if text, err := os.ReadFile(filepath.Join(d, "settings.json")); err != nil || json.Unmarshal(text, &s) != nil {
			continue
		}
		for _, r := range append(append(append(s.Tools.Core, s.Tools.Allowed...), s.CoreTools...), s.AllowedTools...) {
			if geminiShellRe.MatchString(r) {
				allowed += r + "\n"
			}
		}
		for _, r := range append(s.Tools.Exclude, s.ExcludeTools...) {
			if geminiShellRe.MatchString(r) {
				limited += r + "\n"
			}
		}
	}
	return allowed, limited
}

var (
	decisionRe    = regexp.MustCompile(`(?m)^\s*decision\s*=\s*["'](\w+)["']`)
	geminiShellRe = regexp.MustCompile(`^(run_shell_command|ShellTool)\(`)
)

func geminiProjects(dir string) []string {
	var all []string
	for _, d := range parents(dir) {
		all = append(all, filepath.Join(d, ".gemini"))
	}
	return all
}

// mentions looks for the name of a program in the text of some rules.
func mentions(rules, program string) bool {
	return rules != "" && regexp.MustCompile(`(^|[^\w.-])`+regexp.QuoteMeta(baseName(program))+`($|[^\w.-])`).MatchString(rules)
}

// The hooks. Each one reads the agent's event and answers in its format.

func codexHook(data []byte) (map[string]any, bool) {
	// Codex's own rules say which commands run outside its sandbox or ask:
	// they would not recognize the new command.
	var rules string
	var e struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal(data, &e)
	for _, d := range append([]string{codexDir()}, codexProjects(e.Cwd)...) {
		files, _ := filepath.Glob(filepath.Join(d, "rules", "*.rules"))
		for _, f := range files {
			text, _ := os.ReadFile(f)
			rules += string(text) + "\n"
		}
	}
	names := shellNames(filepath.Join(codexDir(), "shell_snapshots"))
	cmd, input, ok := commandBefore(data, "Bash", rewriteOpts{noLists: codexAsks(e.Cwd), skip: func(program string) bool {
		return mentions(rules, program) || names(program)
	}})
	if !ok {
		return nil, false
	}
	input["command"] = cmd
	return map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse",
		// Codex accepts a changed command only together with "allow". Its own
		// approval and sandbox checks still run, on the new command.
		"permissionDecision": "allow",
		"updatedInput":       input,
	}}, true
}

// codexAsks: with "untrusted", Codex asks for every command but the ones it
// knows to only read, such as ls and git log.
func codexAsks(cwd string) bool {
	data, _ := os.ReadFile(filepath.Join(codexDir(), "config.toml"))
	if untrustedRe.Match(data) {
		return true
	}
	for _, m := range untrustedDirRe.FindAllSubmatch(data, -1) {
		if contains(parents(cwd), string(m[1])) {
			return true
		}
	}
	return false
}

var (
	untrustedRe    = regexp.MustCompile(`(?m)^\s*approval_policy\s*=\s*["']untrusted["']`)
	untrustedDirRe = regexp.MustCompile(`(?m)^\s*\[projects\.["']([^"'\]]+)["']\]\s*\n\s*trust_level\s*=\s*["']untrusted["']`)
)

func codexProjects(cwd string) []string {
	var dirs []string
	for _, d := range parents(cwd) {
		dirs = append(dirs, filepath.Join(d, ".codex"))
	}
	return dirs
}

func geminiHook(data []byte) (map[string]any, bool) {
	var e struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal(data, &e)
	// It checks the user's rules after the hook, so on the new command. Its
	// shell is a plain bash that reads none of the user's files.
	cmd, _, ok := commandBefore(data, "run_shell_command", rewriteOpts{skip: ruled(geminiRules(e.Cwd))})
	if !ok {
		return nil, false
	}
	return map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "BeforeTool",
		"tool_input":    map[string]any{"command": cmd},
	}}, true
}

func cursorHook(data []byte) (map[string]any, bool) {
	var allowed, limited string
	var e struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal(data, &e)
	files := []string{filepath.Join(homePath(".cursor"), "cli-config.json")}
	for _, d := range parents(e.Cwd) {
		files = append(files, filepath.Join(d, ".cursor", "cli.json"))
	}
	for _, f := range files {
		var s struct {
			Permissions map[string]json.RawMessage `json:"permissions"`
		}
		if text, err := os.ReadFile(f); err == nil && json.Unmarshal(text, &s) == nil {
			allowed += string(s.Permissions["allow"]) + "\n"
			limited += string(s.Permissions["deny"]) + "\n"
		}
	}
	names, rules := shellNames(""), ruled(allowed, limited)
	cmd, input, ok := commandBefore(data, "Shell", rewriteOpts{skip: func(program string) bool {
		return rules(program) || names(program)
	}})
	if !ok {
		return nil, false
	}
	input["command"] = cmd
	// No "permission": Cursor then asks or not as it does for any command.
	return map[string]any{"updated_input": input}, true
}

// commandBefore reads an event sent before a shell command runs and returns
// the command to run instead.
func commandBefore(data []byte, tool string, o rewriteOpts) (string, map[string]any, bool) {
	var e struct {
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if json.Unmarshal(data, &e) != nil || e.ToolName != tool {
		return "", nil, false
	}
	if bg, _ := e.ToolInput["is_background"].(bool); bg {
		return "", nil, false
	}
	cmd, _ := e.ToolInput["command"].(string)
	o.goos = runtime.GOOS
	cmd, ok := rewriteCommand(cmd, o)
	return cmd, e.ToolInput, ok
}

// Antigravity cuts the middle of an output past about 10,000 characters and
// says in which file the rest is, inside the folder of the conversation.
var antigravityFileRe = regexp.MustCompile(`^The tool's output was truncated[^\n]*file://(\S+?)\.?\n`)

func antigravityHook(data []byte) (map[string]any, bool) {
	var e struct {
		Event    string `json:"hookEventName"`
		ToolCall struct {
			Name string         `json:"name"`
			Args map[string]any `json:"args"`
		} `json:"toolCall"`
		Result string `json:"result"`
		Cwd    string `json:"cwd"`
		Folder string `json:"artifactDirectoryPath"`
	}
	if json.Unmarshal(data, &e) != nil || e.ToolCall.Name != "run_command" {
		return nil, false
	}
	cmd, _ := e.ToolCall.Args["CommandLine"].(string)
	if e.Event == "PreToolUse" {
		daemon, _ := e.ToolCall.Args["IsDaemon"].(bool)
		return antigravityBefore(cmd, daemon)
	}
	if strings.HasPrefix(e.Result, "Tool is running") { // in the background: this is not its output yet
		return nil, false
	}
	body, shown := e.Result, len(e.Result)
	if m := antigravityFileRe.FindStringSubmatch(body); m != nil {
		path, err := url.PathUnescape(m[1])
		if err != nil {
			path = m[1]
		}
		if len(path) > 2 && path[0] == '/' && path[2] == ':' { // /C:/Users/…
			path = path[1:]
		}
		if e.Folder == "" || !within(path, e.Folder) {
			return nil, false
		}
		text, err := readUpTo(path, captureLimit)
		if err != nil {
			return nil, false
		}
		body = string(text)
	}
	// The result starts with the exit code: keep that part out of the cut.
	head := ""
	if i := strings.Index(body, "Command output:\n"); i >= 0 && i < 400 {
		i += len("Command output:\n")
		head, body = body[:i], body[i:]
	}
	short, _, ok := shrink(result{cmd: cmd, cwd: e.Cwd, stdout: body, shown: shown, failed: exitedRe.MatchString(head)})
	if !ok {
		return nil, false
	}
	return map[string]any{"overwriteResult": head + short}, true
}

// antigravityBefore wraps tests and builds. A command that takes more than ten
// seconds goes to the background there, and its output arrives later in a
// message that no hook can change.
func antigravityBefore(cmd string, daemon bool) (map[string]any, bool) {
	if daemon {
		return nil, false
	}
	names, rules := shellNames(""), ruled(antigravityRules())
	short, ok := rewriteCommand(cmd, rewriteOpts{goos: runtime.GOOS, after: true, skip: func(program string) bool {
		return rules(program) || names(program)
	}})
	if !ok {
		return nil, false
	}
	// No "decision": Antigravity then asks or not as it does for any command.
	return map[string]any{"overwrite": map[string]any{"CommandLine": short}}, true
}

// antigravityRules returns the user's rules about commands, such as
// command(npm test), in the files of its CLI and its app.
func antigravityRules() (allowed, limited string) {
	base := homePath(".gemini")
	var files []string
	for _, pattern := range []string{"config/config.json", "config/projects/*.json", "antigravity*/settings.json"} {
		more, _ := filepath.Glob(filepath.Join(base, filepath.FromSlash(pattern)))
		files = append(files, more...)
	}
	// looks everywhere in each file: their shape changes from version to version
	var collect func(v any, list string)
	collect = func(v any, list string) {
		switch v := v.(type) {
		case map[string]any:
			for key, x := range v {
				collect(x, key)
			}
		case []any:
			for _, x := range v {
				collect(x, list)
			}
		case string:
			switch {
			case !strings.HasPrefix(v, "command(") && !strings.HasPrefix(v, "unsandboxed("):
			case strings.Contains(strings.ToLower(list), "allow"):
				allowed += v + "\n"
			default:
				limited += v + "\n"
			}
		}
	}
	for _, f := range files {
		var v any
		if text, err := os.ReadFile(f); err == nil && json.Unmarshal(text, &v) == nil {
			collect(v, "")
		}
	}
	return allowed, limited
}

// within says if path is inside dir.
func within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && filepath.IsLocal(rel)
}

// Copilot CLI saves an output past 20 KB in a file and shows its first 500
// characters.
var copilotFileRe = regexp.MustCompile(`^Output too large to read at once \([^\n]*\)\. Saved to: ([^\n]+\.txt)\n`)

const copilotTools = "bash|powershell|read_bash|read_powershell"

var copilotToolRe = regexp.MustCompile("^(" + copilotTools + ")$")

func copilotHook(data []byte) (map[string]any, bool) {
	var e struct {
		ToolName   string          `json:"toolName"`
		ToolArgs   json.RawMessage `json:"toolArgs"`
		Cwd        string          `json:"cwd"`
		ToolResult struct {
			Type string `json:"resultType"`
			Text string `json:"textResultForLlm"`
		} `json:"toolResult"`
	}
	if json.Unmarshal(data, &e) != nil || !copilotToolRe.MatchString(e.ToolName) {
		return nil, false
	}
	// read_bash gives the rest of a command that took long: it doesn't say which.
	args := struct {
		Command string `json:"command"`
	}{"(long command)"}
	raw := e.ToolArgs
	var asText string
	if json.Unmarshal(raw, &asText) == nil { // some versions send the arguments as a string
		raw = json.RawMessage(asText)
	}
	if json.Unmarshal(raw, &args) != nil {
		return nil, false
	}
	// The last line tells the exit code, or that the command is still running:
	// keep it out of the cut.
	body, tail := e.ToolResult.Text, ""
	if i := strings.LastIndex(body, "\n<"); i >= 0 && (strings.Contains(body[i:], "exit") || strings.Contains(body[i:], "shellId")) {
		body, tail = body[:i], body[i:]
	}
	full := ""
	if m := copilotFileRe.FindStringSubmatch(body); m != nil {
		if full = m[1]; !strings.Contains(filepath.Base(full), "copilot-tool-output") {
			return nil, false
		}
		body = ""
	}
	short, _, ok := shrink(result{cmd: args.Command, cwd: e.Cwd, stdout: body, full: full, shown: len(e.ToolResult.Text),
		failed: exitedRe.MatchString(tail) || e.ToolResult.Type == "failure"})
	if !ok {
		return nil, false
	}
	kind := e.ToolResult.Type
	if kind == "" {
		kind = "success"
	}
	return map[string]any{"modifiedResult": map[string]any{"resultType": kind, "textResultForLlm": short + tail}}, true
}

// exitedRe: what some agents write next to an output when the command failed.
var exitedRe = regexp.MustCompile(`(?i)exit(ed with)? (code|status):? (-|[1-9])|command failed`)

func opencodeHook(data []byte) (map[string]any, bool) {
	var e struct {
		Command string `json:"command"`
		Output  string `json:"output"`
		Full    string `json:"full"`
		Exit    int    `json:"exit"`
		Cwd     string `json:"cwd"`
	}
	if json.Unmarshal(data, &e) != nil {
		return nil, false
	}
	shown := len(e.Output)
	if e.Full != "" { // Output is only the end of it, with a note about the file
		if st, err := os.Stat(e.Full); err != nil || st.Size() == 0 {
			return nil, false
		}
		e.Output = ""
	}
	short, _, ok := shrink(result{cmd: e.Command, cwd: e.Cwd, stdout: e.Output, full: e.Full, shown: shown, failed: e.Exit != 0})
	if !ok {
		return nil, false
	}
	if e.Exit != 0 {
		short += fmt.Sprintf("\n[exit code %d]", e.Exit)
	}
	return map[string]any{"output": short}, true
}
