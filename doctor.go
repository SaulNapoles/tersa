package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// doctor checks each piece of the setup and says how to fix what's missing.
func doctor() int {
	problems := 0
	ok := func(format string, a ...any) { fmt.Printf("  ok    "+format+"\n", a...) }
	bad := func(format string, a ...any) {
		problems++
		fmt.Printf("  FIX   "+format+"\n", a...)
	}
	fmt.Printf("tersa %s (%s/%s) at %s\n", version, runtime.GOOS, runtime.GOARCH, selfPath())

	sh := detectShell()
	s := NewSession("")
	defer s.Close()
	r := s.Run("echo tersa-ok", "", 20*time.Second, false)
	if r.Exit == 0 && strings.Contains(string(r.Output), "tersa-ok") {
		ok("shell: %s (%s)", sh.path, sh.kind)
	} else {
		bad("shell %s did not run a test command (exit %d): %s", sh.path, r.Exit, strings.TrimSpace(string(r.Output)))
	}
	if sh.kind == "powershell" {
		fmt.Println("        note: Git for Windows was not found, so commands run in PowerShell and `export` does not persist between calls.")
	}

	dir := storeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		bad("cannot create %s: %v", dir, err)
	} else if f, err := os.CreateTemp(dir, "check-*"); err != nil {
		bad("cannot write to %s: %v", dir, err)
	} else {
		f.Close()
		os.Remove(f.Name())
		ok("saved outputs go to %s", dir)
	}

	installed, others, wraps := 0, []string{}, false
	for _, a := range agentList() {
		data, err := os.ReadFile(a.file())
		here := err == nil && hasOurHook(a, data)
		switch {
		case here && !hookWorks(a):
			bad("%s: the hook in %s points to a tersa that is not there; run `tersa install`", a.name, a.file())
		case here:
			installed++
			wraps = wraps || a.wraps(data)
			ok("%s: %s (%s); %s", a.name, howWith(a, data), a.file(), lastRun(a))
		case a.found():
			others = append(others, a.id)
		}
	}
	if wraps && !sameFile(wrapperPath(), selfPath()) {
		fmt.Printf("  note  %s is missing, so commands run as `tersa wrap …`; `tersa install` creates it\n", wrapName)
	}
	if installed == 0 {
		bad("no agent uses tersa yet; run `tersa install`")
	}
	if len(others) > 0 {
		fmt.Printf("  note  also on this computer, without tersa: `tersa install --agent %s`\n", strings.Join(others, ","))
	}
	settings := filepath.Join(claudeDir(), "settings.json")
	if data, err := os.ReadFile(settings); err == nil {
		for _, name := range otherCompactors(data) {
			fmt.Printf("  note  %s also has a hook on Bash: it changes commands before tersa sees their output, so results can be cut twice. Keep only one of the two.\n", name)
		}
	}

	if claude, err := exec.LookPath("claude"); err == nil {
		out, err := exec.Command(claude, "mcp", "get", "tersa").CombinedOutput()
		if err == nil && strings.Contains(string(out), "tersa") {
			ok("MCP server registered: its tools add about 1,000 tokens to every request (`tersa install --no-mcp` removes them)")
		}
	}
	if problems == 0 {
		fmt.Println("All good. `tersa cost` shows where the cost of your sessions goes.")
	}
	return problems
}

// wraps says if tersa changes this agent's commands before they run.
func (a agent) wraps(settings []byte) bool {
	return a.how != howAfter || a.id == "claude" && hasWrap(settings)
}

// lastRun says when an agent last called its hook.
func lastRun(a agent) string {
	st, err := os.Stat(seenFile(a.id))
	if err != nil {
		text := "it has not run yet"
		if a.note != "" {
			text += ". " + a.note
		}
		return text
	}
	switch ago := time.Since(st.ModTime()); {
	case ago < 2*time.Minute:
		return "it ran just now"
	case ago < 2*time.Hour:
		return fmt.Sprintf("it last ran %d minutes ago", int(ago.Minutes()))
	case ago < 48*time.Hour:
		return fmt.Sprintf("it last ran %d hours ago", int(ago.Hours()))
	default:
		return fmt.Sprintf("it last ran %d days ago", int(ago.Hours()/24))
	}
}

// hasOurHook looks for tersa in an agent's file.
func hasOurHook(a agent, data []byte) bool {
	if a.own {
		return strings.Contains(string(data), "tersa")
	}
	if a.id == "antigravity" {
		root, err := parseOrdered(data)
		return err == nil && root.vals["tersa"] != nil
	}
	return ourCommand(data) != ""
}

var commandRe = regexp.MustCompile(`"command"\s*:\s*("(?:[^"\\]|\\.)*")`)

// ourCommand is tersa's command line in a settings file, or "".
func ourCommand(data []byte) string {
	for _, m := range commandRe.FindAllSubmatch(data, -1) {
		var cmd string
		if json.Unmarshal(m[1], &cmd) == nil && isOurs(cmd) {
			return cmd
		}
	}
	return ""
}

// hookWorks: the program named in the hook exists.
func hookWorks(a agent) bool {
	data, _ := os.ReadFile(a.file())
	cmd := ourCommand(data)
	if cmd == "" {
		return true // a plugin file: it does nothing if tersa is gone
	}
	program := strings.Trim(cmd[:strings.LastIndex(cmd, " hook")], "'")
	_, err := exec.LookPath(strings.ReplaceAll(program, `'\''`, "'"))
	return err == nil
}

// otherCompactors finds hooks of similar tools in settings.json.
func otherCompactors(data []byte) []string {
	var s struct {
		Hooks map[string][]hookGroup `json:"hooks"`
	}
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	var found []string
	for _, name := range []string{"rtk", "fastsh"} {
		re := regexp.MustCompile(`(^|[/\\\s"'])` + name + `(\.exe|-rewrite\.sh)?($|[\s"'])`)
		for _, g := range s.Hooks["PreToolUse"] {
			for _, h := range g.Hooks {
				if re.MatchString(h.Command) && !contains(found, name) {
					found = append(found, name)
				}
			}
		}
	}
	return found
}
