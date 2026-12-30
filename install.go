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
	"strings"
)

// ordered keeps the key order of a JSON object so we don't reshuffle
// the user's settings file.
type ordered struct {
	keys []string
	vals map[string]json.RawMessage
}

func parseOrdered(data []byte) (*ordered, error) {
	o := &ordered{vals: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(data)) == 0 {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected a JSON object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k := kt.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if _, dup := o.vals[k]; !dup {
			o.keys = append(o.keys, k)
		}
		o.vals[k] = v
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("there is something after the closing brace")
	}
	return o, nil
}

func (o *ordered) set(k string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = b
	return nil
}

func (o *ordered) del(k string) {
	if _, ok := o.vals[k]; !ok {
		return
	}
	delete(o.vals, k)
	for i, kk := range o.keys {
		if kk == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

func (o *ordered) bytes() []byte {
	var b bytes.Buffer
	b.WriteString("{")
	for i, k := range o.keys {
		if i > 0 {
			b.WriteString(",")
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteString(":")
		b.Write(o.vals[k])
	}
	b.WriteString("}")
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		return b.Bytes()
	}
	out.WriteByte('\n')
	return out.Bytes()
}

func claudeDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude")
}

func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return "tersa"
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

type hookEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

type hookGroup struct {
	Matcher string      `json:"matcher,omitempty"`
	Hooks   []hookEntry `json:"hooks"`
}

// oursRe wants the program to be tersa: another one can be in a folder with
// that name.
var oursRe = regexp.MustCompile(`(^|[\s/\\"'])tersa[^\s/\\"']*["']? hook( [a-z]+)?$`)

func isOurs(cmd string) bool {
	return oursRe.MatchString(strings.TrimSpace(cmd))
}

// editSettings adds (or removes) our PostToolUse hook and, optionally, allow
// rules for the read-only tools. Returns the new file content.
func editSettings(data []byte, hookCmd string, addHook, allowRO, remove bool) ([]byte, error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, fmt.Errorf("could not read settings.json: %v", err)
	}
	if err := setHookGroup(root, "PostToolUse", "Bash|PowerShell", hookCmd, 10, remove || !addHook); err != nil {
		return nil, err
	}

	ro := []string{"mcp__tersa__show", "mcp__tersa__outline"}
	if allowRO || remove {
		perms, err := parseOrdered(root.vals["permissions"])
		if err != nil {
			return nil, fmt.Errorf("permissions is not an object: %v", err)
		}
		var allow []string
		if raw, ok := perms.vals["allow"]; ok {
			if err := json.Unmarshal(raw, &allow); err != nil {
				return nil, fmt.Errorf("permissions.allow is not a list of strings")
			}
		}
		var kept []string
		for _, a := range allow {
			if !contains(ro, a) {
				kept = append(kept, a)
			}
		}
		if !remove {
			kept = append(kept, ro...)
		}
		if len(kept) > 0 || perms.vals["allow"] != nil {
			if kept == nil {
				kept = []string{}
			}
			_ = perms.set("allow", kept)
		}
		if len(perms.keys) > 0 {
			_ = root.set("permissions", json.RawMessage(perms.bytes()))
		}
	}
	return root.bytes(), nil
}

// editWrap adds or removes the optional PreToolUse hook of Claude Code.
func editWrap(data []byte, hookCmd string, on bool) ([]byte, error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, err
	}
	if err := setHookGroup(root, "PreToolUse", "Bash", hookCmd, 10, !on); err != nil {
		return nil, err
	}
	return root.bytes(), nil
}

var wrapHookRe = regexp.MustCompile(`tersa[^"\n]* hook before"`)

func hasWrap(data []byte) bool { return wrapHookRe.Match(data) }

// withoutOurs returns a hook group without tersa's entries, or nil if none is
// left. Groups of other tools come back untouched, with every field they have.
func withoutOurs(g json.RawMessage) (json.RawMessage, error) {
	o, err := parseOrdered(g)
	if err != nil {
		return nil, err
	}
	var entries, kept []json.RawMessage
	if err := json.Unmarshal(o.vals["hooks"], &entries); err != nil {
		return nil, err
	}
	for _, e := range entries {
		var h hookEntry
		if json.Unmarshal(e, &h) != nil || !isOurs(h.Command) {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(entries) {
		return g, nil
	}
	if len(kept) == 0 {
		return nil, nil
	}
	_ = o.set("hooks", kept)
	return o.bytes(), nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// hookCommand is the command line Claude Code runs for the hook. On Windows
// hooks may run in Git Bash or PowerShell, so we use forward slashes (both
// accept them) and fall back to the PATH when the path has spaces.
func hookCommand(self, goos string) string {
	if goos == "windows" {
		p := strings.ReplaceAll(self, `\`, "/")
		if strings.ContainsAny(p, " '\"$`") {
			return "tersa hook"
		}
		return p + " hook"
	}
	return shellQuote(self) + " hook"
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " '\"$`\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type installOpts struct {
	Agent                                       string
	DryRun, NoHook, MCP, NoMCP, AllowRO, Remove bool
	Wrap, NoWrap                                bool
}

func install(o installOpts) error {
	agents, err := pickAgents(o.Agent, o.Remove)
	if err != nil {
		return err
	}
	verb := "Installing"
	if o.Remove {
		verb = "Removing"
	}
	fmt.Printf("%s tersa (%s)\n", verb, selfPath())
	if o.Remove && len(agents) == 0 {
		fmt.Println("No agent uses tersa.")
		return forget(o, agents)
	}
	var failed []string
	var notes []string
	for _, a := range agents {
		changed, err := installAgent(a, o)
		if err != nil {
			// one agent with an unusual file must not stop the others
			fmt.Printf("%s: %s was not changed: %v\n", a.name, a.file(), err)
			failed = append(failed, a.name)
			continue
		}
		if a.id == "claude" {
			if err := installMCP(o); err != nil {
				return err
			}
		}
		if changed && a.note != "" && !o.Remove {
			notes = append(notes, a.name+": "+a.note)
		}
		if a.id == "claude" && changed && !o.Remove && !o.NoWrap && !o.NoHook && !o.DryRun {
			if data, _ := os.ReadFile(a.file()); !hasWrap(data) {
				notes = append(notes, a.name+": tests and builds that fail still arrive cut; `tersa install --wrap` fixes that (see Permissions in the README).")
			}
		}
	}
	if !o.DryRun {
		if !wrapperNeeded() {
			if err := unlinkWrapper(); err != nil && o.Remove {
				fmt.Printf("· %s is still there, because it can't be deleted while tersa runs: delete it together with tersa\n", wrapperPath())
			}
		} else if err := linkWrapper(); err != nil {
			fmt.Printf("· commands will run as `tersa wrap …`, because %s could not be created: %v\n", wrapName, err)
		}
	}
	for _, n := range notes {
		fmt.Println("! " + n)
	}
	if len(failed) > 0 {
		return fmt.Errorf("could not set up %s", strings.Join(failed, ", "))
	}
	if o.Remove {
		if err := forget(o, agents); err != nil {
			return err
		}
	}
	switch {
	case o.DryRun:
	case o.Remove:
		fmt.Println("Done. Restart your agent.")
	default:
		fmt.Println("Done. Restart your agent to load it.")
	}
	return nil
}

// forget deletes what tersa saved, once no agent uses it.
func forget(o installOpts, removed []agent) error {
	left := func(id string) bool {
		for _, a := range removed {
			if a.id == id {
				return false
			}
		}
		return true
	}
	if o.Agent != "" && o.Agent != "all" && left("claude") {
		return nil // Claude Code can have the MCP server without the hook
	}
	for _, a := range agentList() {
		if data, err := os.ReadFile(a.file()); left(a.id) && err == nil && hasOurHook(a, data) {
			return nil
		}
	}
	n, err := deleteSaved(o.DryRun)
	if err != nil {
		return fmt.Errorf("some saved outputs could not be deleted: %v", err)
	}
	what := fmt.Sprintf("%d saved outputs", n)
	if n == 1 {
		what = "1 saved output"
	}
	switch {
	case n > 0 && o.DryRun:
		fmt.Println("· would delete " + what)
	case n > 0:
		fmt.Println("· deleted " + what)
	}
	if fileExists(usageFile()) {
		fmt.Printf("· your savings stay in %s: delete it if you don't want them\n", usageFile())
	}
	return nil
}

// wrapperNeeded says if some agent has its commands wrapped.
func wrapperNeeded() bool {
	for _, a := range agentList() {
		if data, err := os.ReadFile(a.file()); err == nil && hasOurHook(a, data) && a.wraps(data) {
			return true
		}
	}
	return false
}

// emptySettings: an agent's file says nothing any more.
func emptySettings(data []byte) bool {
	root, err := parseOrdered(data)
	if err != nil {
		return false
	}
	for _, k := range root.keys {
		if k != "version" && string(root.vals[k]) != "{}" {
			return false
		}
	}
	return true
}

// installAgent adds tersa to one agent, or removes it, and reports what it did.
func installAgent(a agent, o installOpts) (changed bool, err error) {
	file := a.file()
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	exists := err == nil
	if o.Remove && !exists {
		return false, nil
	}
	if a.own && exists && !bytes.Contains(data, []byte("tersa")) {
		return false, fmt.Errorf("it was not written by tersa")
	}
	var out []byte
	if a.id == "claude" {
		if o.NoHook && !o.AllowRO && !o.Remove {
			return false, nil
		}
		out, err = editSettings(data, agentCommand(""), !o.NoHook, o.AllowRO, o.Remove)
		if err == nil {
			// a plain install keeps what was chosen before
			on := !o.Remove && !o.NoWrap && !o.NoHook && (o.Wrap || hasWrap(data))
			out, err = editWrap(out, agentCommand("before"), on)
		}
	} else {
		out, err = a.edit(data, o.Remove)
		if o.Remove && hasOurHook(a, data) && emptySettings(out) {
			out = nil // there was only tersa in it
		}
	}
	if err != nil {
		return false, err
	}
	if o.Remove {
		fmt.Println(a.name + ":")
	} else {
		fmt.Printf("%s: %s\n", a.name, howWith(a, out))
	}
	switch {
	case out == nil && o.DryRun:
		fmt.Printf("· would delete %s\n", file)
	case out == nil:
		if err := os.Remove(file); err != nil {
			return false, err
		}
		fmt.Printf("· deleted %s\n", file)
	case bytes.Equal(bytes.TrimSpace(out), bytes.TrimSpace(data)):
		fmt.Printf("· %s is already up to date\n", file)
		return false, nil
	case o.DryRun:
		fmt.Printf("· would change %s to:\n%s\n", file, out)
	default:
		old := data
		if a.own {
			old = nil // it's ours: no backup needed
		}
		if err := writeSettings(file, old, out); err != nil {
			return false, err
		}
		fmt.Printf("· updated %s\n", file)
	}
	return true, nil
}

// howWith describes what tersa does in an agent with these settings.
func howWith(a agent, settings []byte) string {
	if a.id == "claude" && hasWrap(settings) {
		return a.how + ", and wraps long tests and builds before they run"
	}
	return a.how
}

// installMCP registers or removes the MCP server, through the claude CLI. It is
// opt-in: its tool definitions are sent with every request, while the hook
// costs nothing until it helps.
func installMCP(o installOpts) error {
	if !o.MCP && !o.NoMCP && !o.Remove {
		return nil
	}
	addMCP := o.MCP && !o.Remove
	rm := []string{"mcp", "remove", "--scope", "user", "tersa"}
	add := []string{"mcp", "add", "--scope", "user", "tersa", "--", selfPath(), "mcp"}
	claude, lerr := exec.LookPath("claude")
	switch {
	case o.DryRun:
		fmt.Printf("· would run: claude %s\n", strings.Join(rm, " "))
		if addMCP {
			fmt.Printf("· would run: claude %s\n", strings.Join(add, " "))
		}
	case lerr != nil:
		if addMCP {
			fmt.Printf("· the claude command was not found; run this yourself:\n    claude %s\n", strings.Join(add, " "))
		}
	default:
		err := exec.Command(claude, rm...).Run() // it fails if it wasn't there
		if !addMCP {
			if err == nil {
				fmt.Println("· removed the MCP server")
			}
			return nil
		}
		c := exec.Command(claude, add...)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("claude mcp add failed: %v", err)
		}
		fmt.Println("· MCP server registered (user scope)")
	}
	return nil
}
