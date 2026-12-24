package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// measure is a hidden subcommand used for the benchmark in BENCHMARKS.md.
// It compares what Claude Code would show without tersa (with the
// limits in its documentation) with what tersa shows, and checks that
// key facts survive in each.
type corpusItem struct {
	File  string   `json:"file"`
	Cmd   string   `json:"cmd"`
	Desc  string   `json:"desc"`
	Exit  int      `json:"exit"`
	Facts []string `json:"facts"`
}

// claudeCodeView reproduces what Claude Code gives the model for a Bash result
// (documented under "Output limits" in its tools reference):
//   - success: inline up to 30,000 chars; past that, a file path and a preview
//     of the first 2,000.
//   - failure: up to 10,000 chars; past that, the head and tail of the first
//     30,000 chars, so the real end of a longer output is lost.
func claudeCodeView(s string, exit int) string {
	const window, failCap, preview = 30000, 10000, 2000
	if exit != 0 {
		if len(s) <= failCap {
			return s
		}
		w := s[:min(len(s), window)]
		return w[:failCap/2] + fmt.Sprintf("\n\n... [%d characters truncated] ...\n\n", len(w)-failCap) + w[len(w)-failCap/2:]
	}
	if len(s) <= window {
		return s
	}
	return fmt.Sprintf("<persisted-output>\nOutput too large (%.1fKB). Full output saved to: /path/to/session/tool-results/output.txt\n\nPreview (first 2KB):\n%s\n...\n</persisted-output>", float64(len(s))/1024, s[:preview])
}

// claudePreview is about what claudeCodeView gives for a long output.
const claudePreview = 2200

// hookView is what the model gets with the Bash hook installed. file holds
// the whole output, as Claude Code provides it for long results.
func hookView(cmd, raw, file string, exit int) string {
	if exit != 0 { // hooks can't replace the output of failed commands
		return claudeCodeView(raw, exit)
	}
	stdout := raw
	if len(raw) > 30000 {
		stdout = raw[:30000]
	} else {
		file = ""
	}
	resp, ok := hookResponse(persistedEvent(cmd, stdout, file))
	if !ok {
		return claudeCodeView(raw, exit)
	}
	up := resp["hookSpecificOutput"].(map[string]any)["updatedToolOutput"].(map[string]any)
	return up["stdout"].(string) + up["stderr"].(string)
}

// wrapView is what the model gets with `tersa install --wrap`.
func wrapView(cmd, raw, file string, exit int) string {
	if _, ok := rewriteCommand(cmd, rewriteOpts{goos: "linux", after: true}); !ok {
		return hookView(cmd, raw, file, exit)
	}
	if short, _, ok := shrink(result{cmd: cmd, stdout: raw}); ok {
		raw = short
	}
	return claudeCodeView(raw, exit)
}

func countFacts(text string, facts []string) int {
	n := 0
	for _, f := range facts {
		if strings.Contains(text, f) {
			n++
		}
	}
	return n
}

func runMeasure(manifest string) error {
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	var items []corpusItem
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	dir := filepath.Dir(manifest)
	names := []string{"Without tersa", "Hook", "Hook and `--wrap`", "`run` tool"}
	fmt.Println("| Output | " + strings.Join(names, " | ") + " |")
	fmt.Println("|---|" + strings.Repeat("---:|", len(names)))
	total, kept, facts := make([]int, len(names)), make([]int, len(names)), 0
	for _, it := range items {
		raw, err := os.ReadFile(filepath.Join(dir, "corpus", it.File))
		if err != nil {
			return err
		}
		file := filepath.Join(dir, "corpus", it.File)
		row := "| " + it.Desc + " |"
		facts += len(it.Facts)
		for j, v := range []string{
			claudeCodeView(string(raw), it.Exit),
			hookView(it.Cmd, string(raw), file, it.Exit),
			wrapView(it.Cmd, string(raw), file, it.Exit),
			Format(RunResult{Command: it.Cmd, Output: raw, Exit: it.Exit}, intentBudget(it.Cmd, 6000), false),
		} {
			n := countFacts(v, it.Facts)
			total[j] += len(v)
			kept[j] += n
			row += fmt.Sprintf(" %d · %d/%d |", len(v), n, len(it.Facts))
		}
		fmt.Println(row)
	}
	row := "| **Total** |"
	for j := range total {
		row += fmt.Sprintf(" **%d · %d/%d** |", total[j], kept[j], facts)
	}
	fmt.Println(row)
	row = "| Smaller | |"
	for j := 1; j < len(total); j++ {
		row += fmt.Sprintf(" %.0f%% |", pct(total[0], total[j]))
	}
	fmt.Println(row)
	return nil
}

// sessionModel estimates the cost of a whole Claude Code session that runs
// the corpus commands and then keeps working for `after` more turns, in
// "input-token equivalents": cache read 0.1x, cache write 1.25x, output 5x
// (Anthropic's published price ratios). Tokens are estimated as chars/4.
func sessionModel(calls [][]int, base, after int) float64 {
	const outPerTurn = 150 // tokens the model writes per tool call
	ctx := float64(base)
	cost := 0.0
	for _, call := range calls {
		res := 0
		for _, c := range call {
			res += c
		}
		cost += ctx*0.1 + outPerTurn*5 // read cached context, write the call
		newTok := float64(res)/4 + outPerTurn
		cost += newTok * 1.25 // result enters the cache on the next request
		ctx += newTok
	}
	for i := 0; i < after; i++ {
		cost += ctx*0.1 + outPerTurn*5 + 300*1.25
		ctx += 300 + outPerTurn
	}
	return cost
}

func runSessionModel(manifest string) error {
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	var items []corpusItem
	if err := json.Unmarshal(data, &items); err != nil {
		return err
	}
	dir := filepath.Dir(manifest)
	raws := make([][]byte, len(items))
	var noTool, hookOnly, wrapped, tersaRun [][]int
	for i, it := range items {
		raws[i], _ = os.ReadFile(filepath.Join(dir, "corpus", it.File))
		base := claudeCodeView(string(raws[i]), it.Exit)
		h := len(hookView(it.Cmd, string(raws[i]), filepath.Join(dir, "corpus", it.File), it.Exit))
		noTool = append(noTool, []int{len(base)})
		hookOnly = append(hookOnly, []int{h})
		wrapped = append(wrapped, []int{len(wrapView(it.Cmd, string(raws[i]), filepath.Join(dir, "corpus", it.File), it.Exit))})
	}
	// With the MCP tools, independent commands go in batches (shared budget
	// of 12,000 chars per batch), as the server instructions ask.
	groups := [][]int{{2, 3, 8, 9, 10}, {0}, {1, 4, 5, 6}, {7}, {11}}
	for _, g := range groups {
		need := make([]int, len(g))
		for j, i := range g {
			need[j] = len(Digest(raws[i], DigestOptions{}).Text) + 80
		}
		alloc := shareBudget(need, 12000)
		if len(g) == 1 {
			alloc[0] = 6000
		}
		var sizes []int
		for j, i := range g {
			sizes = append(sizes, len(Format(RunResult{Command: items[i].Cmd, Output: raws[i], Exit: items[i].Exit}, alloc[j], len(g) > 1)))
		}
		tersaRun = append(tersaRun, sizes)
	}
	fmt.Println("| Scenario | Tool calls | Cost with 10 more turns | Cost with 40 more turns |")
	fmt.Println("|---|---:|---:|---:|")
	a10, a40 := sessionModel(noTool, 30000, 10), sessionModel(noTool, 30000, 40)
	for _, row := range []struct {
		name  string
		calls [][]int
	}{{"Without tersa", noTool}, {"Hook", hookOnly}, {"Hook and `--wrap`", wrapped}, {"Hook and MCP tools (batches)", tersaRun}} {
		c10, c40 := sessionModel(row.calls, 30000, 10), sessionModel(row.calls, 30000, 40)
		fmt.Printf("| %s | %d | %.0f (%.0f%% less) | %.0f (%.0f%% less) |\n", row.name, len(row.calls), c10, 100*(a10-c10)/a10, c40, 100*(a40-c40)/a40)
	}
	return nil
}
