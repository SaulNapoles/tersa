package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// hookInput is what Claude Code sends to a PostToolUse hook.
type hookInput struct {
	HookEventName string                     `json:"hook_event_name"`
	Cwd           string                     `json:"cwd"`
	ToolName      string                     `json:"tool_name"`
	ToolInput     map[string]any             `json:"tool_input"`
	ToolResponse  map[string]json.RawMessage `json:"tool_response"`
}

func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

// runHook reads a PostToolUse event and, when a Bash result is large, prints
// a hookSpecificOutput.updatedToolOutput with the compacted version.
// It never fails loudly: on anything unexpected it prints nothing, and
// Claude Code keeps the original output.
//
// agent says who is calling: "" is Claude Code, the others are in agents.go.
func runHook(agent string, in io.Reader, out io.Writer) {
	data, err := io.ReadAll(io.LimitReader(in, 64<<20))
	if err != nil {
		return
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff")) // some agents on Windows send one
	answer := hookResponse
	empty := ""
	if agent != "" {
		a, ok := findAgent(agent)
		if !ok || a.hook == nil {
			return
		}
		answer, empty = a.hook, a.nothing
	}
	markSeen(agent)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	var resp map[string]any
	ok := false
	safely(func() { resp, ok = answer(data) })
	if ok {
		_ = enc.Encode(resp)
	} else if empty != "" {
		fmt.Fprintln(out, empty)
	}
}

// safely runs f, and says if it got to the end. A mistake of ours must leave
// the output as it was: Claude Code would show Claude the error of the hook.
func safely(f func()) (ok bool) {
	if hideMistakes {
		defer func() { _ = recover() }()
	}
	f()
	return true
}

var (
	hideMistakes = true      // the tests want to see them
	mistake      = func() {} // the tests make one here
)

// markSeen notes that an agent called its hook, so `tersa doctor` can tell a
// hook that works from one that the agent ignores.
func markSeen(agent string) {
	if os.Getenv("TERSA_NO_STATS") != "" || os.MkdirAll(homeDir(), 0o700) != nil {
		return
	}
	now := time.Now()
	if os.Chtimes(seenFile(agent), now, now) != nil {
		_ = os.WriteFile(seenFile(agent), nil, 0o600)
	}
	collectUsage()
}

func seenFile(agent string) string {
	if agent == "" {
		agent = "claude"
	}
	return filepath.Join(homeDir(), "seen-"+agent)
}

func hookResponse(data []byte) (map[string]any, bool) {
	var h hookInput
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, false
	}
	if (h.ToolName != "Bash" && h.ToolName != "PowerShell") || (h.HookEventName != "" && h.HookEventName != "PostToolUse") || h.ToolResponse == nil {
		return nil, false
	}
	cmd, _ := h.ToolInput["command"].(string)
	if bg, _ := h.ToolInput["run_in_background"].(bool); bg {
		return nil, false
	}
	var isImage bool
	_ = json.Unmarshal(h.ToolResponse["isImage"], &isImage)
	if isImage {
		return nil, false
	}
	var stdout, stderr string
	if err := json.Unmarshal(h.ToolResponse["stdout"], &stdout); err != nil {
		return nil, false
	}
	_ = json.Unmarshal(h.ToolResponse["stderr"], &stderr)
	// Past ~30,000 chars Claude Code puts only the start in stdout and saves
	// everything to a file: digest the file, or the end would be lost.
	var persisted string
	_ = json.Unmarshal(h.ToolResponse["persistedOutputPath"], &persisted)
	shown := len(stdout) + len(stderr)
	if persisted != "" {
		shown = claudePreview
	}
	newOut, newErr, ok := shrink(result{cmd: cmd, cwd: h.Cwd, stdout: stdout, stderr: stderr, full: persisted, shown: shown})
	if !ok {
		return nil, false
	}
	return rewritten(h, newOut, newErr), true
}

// optedOut: the command asks for its output as is, or already went through tersa.
func optedOut(cmd string) bool {
	return optOutRe.MatchString(cmd) || os.Getenv("TERSA_DISABLE_HOOK") != ""
}

// the program can be written with its path, in quotes and with .exe
var optOutRe = regexp.MustCompile(`tersa:raw|tersa(\.\w+)?['"]? (show|run|wrap)\b|tersa-wrap(\.\w+)?['"]? `)

// minSaving is how many characters a cut has to save. If the agent misses
// something it asks again, and one more turn reads the whole conversation
// again: a small cut is a bad bet even when it is right most of the time.
const minSaving = 1500

// result is the output of a command on its way to the model.
type result struct {
	cmd, cwd       string
	stdout, stderr string
	full           string // a file with the whole output, when stdout is only a part
	failed         bool   // its exit code is known and is not 0
	shown          int    // characters the model would read without tersa, for the statistics
	// visible is what the model reads of a text, when another program chooses
	// it, as in | tail -40. Then only a report is worth more than that choice.
	visible func(text string) string
}

// shrink returns a shorter version of a command's output, or ok=false when it
// is better left alone. Every agent's hook goes through here.
func shrink(r result) (newOut, newErr string, ok bool) {
	mistake()
	if optedOut(r.cmd) {
		return "", "", false
	}
	intent := commandIntent(r.cmd)
	if intent == intentContent {
		return "", "", false // the agent asked for this text: cutting it only causes a second read
	}
	if r.full != "" {
		data, err := readUpTo(r.full, captureLimit)
		if err != nil || len(data) < len(r.stdout) {
			return "", "", false
		}
		r.stdout = string(data)
	}
	total := len(r.stdout) + len(r.stderr)
	done := func() {
		if r.visible != nil {
			logStat("hook", r.shown, len(r.visible(newOut)), r.cwd)
			return
		}
		logStat("hook", r.shown, len(newOut)+len(newErr), r.cwd)
	}

	minChars := envInt("TERSA_HOOK_MIN", 6000)
	budget := envInt("TERSA_HOOK_MAX", 4000)
	docs, enough := readsDocs(r.cmd), budget
	if intent == intentSearch {
		minChars, budget = max(minChars, searchBudget/2), max(budget, searchBudget)
		enough = budget
	} else if docs {
		// looking again for what an outline lacks costs more than 12,000 characters
		enough, budget = 3*budget, 2*budget
	}
	ran := origin{Failed: r.failed, Several: severalPrograms(r.cmd)}
	report := ""
	if text := lossless(r.stdout); total < minChars || len(text)+len(r.stderr) <= enough {
		if intent == intentNoise {
			report = shortReport(r.stdout, ran)
		}
		if report == "" {
			// No need to omit lines, but colors, progress bars and repeated
			// prefixes can still go: nothing is lost, so no footer.
			if saved := len(r.stdout) - len(text); saved < 200 || saved*7 < len(r.stdout) || r.visible != nil {
				return "", "", false
			}
			newOut, newErr = text, r.stderr
			done()
			return newOut, newErr, true
		}
	}
	all := clean([]byte(r.stdout))
	skip := len(all) + 1
	if errLines := clean([]byte(r.stderr)); len(errLines) > 0 {
		all = append(append(append([]string{}, all...), "----- stderr -----"), errLines...)
	}
	complete := report != ""
	if complete {
		newOut, newErr = report, r.stderr
	} else {
		// stdout gets most of the budget, stderr the rest (errors are usually short)
		errBudget := 0
		if len(r.stderr) > 0 {
			errBudget = min(budget/4, len(r.stderr))
		}
		main := Digest([]byte(r.stdout), DigestOptions{MaxChars: budget - errBudget, ReportChars: 2 * budget, Search: searches(r.cmd), Docs: docs, Ran: ran})
		if r.visible != nil && !main.Known {
			return "", "", false
		}
		newOut, complete = main.Text, main.Report
		newErr = Digest([]byte(r.stderr), DigestOptions{MaxChars: max(errBudget, 300), Skip: skip, Ran: ran}).Text
	}
	if total-len(newOut)-len(newErr) < minSaving {
		return "", "", false
	}
	id := saveOutput("$ "+r.cmd, all)
	switch {
	case id == "" && !complete: // a sandbox that can't write anywhere
		return "", "", false // without a copy, what is cut would be lost
	case id == "":
	case complete:
		newOut += fmt.Sprintf("\n[whole output, to count or filter: `%s show %s --all | …`]", selfCommand(), id)
	default:
		newOut += fmt.Sprintf("\n[tersa: %d→%d chars · omitted lines: `%s show %s -l A-B` or `-g regex` · to count or filter: `--all | …`]",
			total, len(newOut)+len(newErr), selfCommand(), id)
	}
	done()
	return newOut, newErr, true
}

// shortReport is the report of a finished test run or the complete list of
// problems of a compiler, for outputs that are not long enough to cut in any
// other way.
func shortReport(out string, ran origin) string {
	if len(out) < minSaving {
		return ""
	}
	lines := clean([]byte(out))
	text := ""
	if items, _, ok := testReport(lines, ran); ok {
		text = joinItems(items)
	} else if problems, complete, ok := problemReport(lines, len(out)); ok && complete {
		text = problems
	}
	if text == "" || len(out)-len(text) < minSaving {
		return ""
	}
	return text
}

// lossless is the output without terminal codes and with matches grouped by
// file and paths by folder.
func lossless(s string) string {
	return joinItems(fold(clean([]byte(s)), true, false))
}

// rewritten is the hook's answer: the same result with other text.
func rewritten(h hookInput, stdout, stderr string) map[string]any {
	updated := map[string]any{}
	for k, v := range h.ToolResponse {
		// with these fields Claude Code would cut our text to a 2 KB preview
		if k != "persistedOutputPath" && k != "persistedOutputSize" {
			updated[k] = v
		}
	}
	updated["stdout"] = stdout
	updated["stderr"] = stderr
	return map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "PostToolUse",
			"updatedToolOutput": updated,
		},
	}
}

// selfCommand is how to call tersa from a shell: its name when that is what
// the PATH finds, its full path otherwise.
func selfCommand() string {
	self := selfPath()
	if p, err := exec.LookPath("tersa"); err == nil && sameFile(p, self) {
		return "tersa"
	}
	// tersa-wrap can't show anything: on Windows and with hard links it is
	// another file, next to the one that can
	if dir, name := filepath.Split(self); calledAsWrap(name) {
		if p := filepath.Join(dir, "tersa"+filepath.Ext(name)); fileExists(p) {
			self = p
		}
	}
	return shellQuote(filepath.ToSlash(self))
}

func readUpTo(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// hookEvent builds a PostToolUse event for a Bash call (tests and measure).
func hookEvent(cmd, stdout, stderr string, bg bool) []byte {
	b, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": cmd, "run_in_background": bg},
		"tool_response":   map[string]any{"stdout": stdout, "stderr": stderr, "interrupted": false, "isImage": false, "noOutputExpected": false},
	})
	return b
}

// persistedEvent is the event for an output so long that Claude Code saved it
// to a file (path) and left only its start in stdout.
func persistedEvent(cmd, stdout, path string) []byte {
	r := map[string]any{"stdout": stdout, "stderr": "", "interrupted": false, "isImage": false, "noOutputExpected": false}
	if path != "" {
		r["persistedOutputPath"] = path
		r["persistedOutputSize"] = len(stdout)
	}
	b, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": cmd},
		"tool_response":   r,
	})
	return b
}
