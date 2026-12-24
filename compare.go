package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// runCompare runs each command of the list in dir and measures what Claude
// would read in five setups: nothing installed, rtk (through its own Claude
// Code hook, so it decides what to rewrite), tersa's hook, the hook with
// --wrap, and tersa's run.
func runCompare(list, dir string) error {
	data, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var cases []struct {
		Dir   string   `json:"dir"` // another project, next to dir
		Cmd   string   `json:"cmd"`
		Facts []string `json:"facts"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		return err
	}
	rtk, err := exec.LookPath("rtk")
	if err != nil {
		return fmt.Errorf("rtk not found in PATH")
	}
	tmp, err := os.MkdirTemp("", "tersa-compare")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	os.Setenv("RTK_DB_PATH", filepath.Join(tmp, "rtk.db")) // leave the user's rtk stats alone

	names := []string{"Without", "rtk", "tersa", "tersa `--wrap`", "tersa `run`"}
	fmt.Println("| Command | " + strings.Join(names, " | ") + " |")
	fmt.Println("|---|" + strings.Repeat("---:|", len(names)))
	type result struct {
		views []string
		err   error
	}
	results := make([]result, len(cases))
	sem := make(chan struct{}, 2) // a busy computer makes tests fail
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		go func(i int, dir, cmd string, facts []string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s := NewSession(dir)
			defer s.Close()
			r := s.Run(cmd, "", 2*time.Minute, false)
			raw := string(r.Output)
			for _, f := range facts {
				if !strings.Contains(raw, f) {
					results[i].err = fmt.Errorf("%s: %q is not in the original output (exit %d): %s", cmd, f, r.Exit, shortenLine(raw, 300))
					return
				}
			}
			file := filepath.Join(tmp, fmt.Sprintf("out-%d.txt", i))
			if err := os.WriteFile(file, r.Output, 0o600); err != nil {
				results[i].err = err
				return
			}
			viaRTK := claudeCodeView(raw, r.Exit)
			if rw := rtkRewrite(rtk, cmd); rw != "" {
				k := s.Run(rw, "", 2*time.Minute, false)
				viaRTK = claudeCodeView(string(k.Output), k.Exit)
			}
			results[i].views = []string{
				claudeCodeView(raw, r.Exit),
				viaRTK,
				hookView(cmd, raw, file, r.Exit),
				wrapView(cmd, raw, file, r.Exit),
				Format(r, intentBudget(cmd, 6000), false),
			}
		}(i, filepath.Join(dir, c.Dir), c.Cmd, c.Facts)
	}
	wg.Wait()
	total, kept, facts := make([]int, len(names)), make([]int, len(names)), 0
	for i, c := range cases {
		if results[i].err != nil {
			return results[i].err
		}
		row := "| `" + c.Cmd + "` |"
		facts += len(c.Facts)
		for j, v := range results[i].views {
			n := countFacts(v, c.Facts)
			total[j] += len(v)
			kept[j] += n
			row += fmt.Sprintf(" %d · %d/%d |", len(v), n, len(c.Facts))
		}
		fmt.Println(row)
	}
	row := "| **Total** |"
	for i := range total {
		row += fmt.Sprintf(" **%d · %d/%d** |", total[i], kept[i], facts)
	}
	fmt.Println(row)
	return nil
}

// rtkRewrite asks rtk's PreToolUse hook what it would run instead of cmd.
// It returns "" when rtk leaves the command alone.
func rtkRewrite(rtk, cmd string) string {
	ev, _ := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "tool_name": "Bash",
		"tool_input": map[string]any{"command": cmd},
	})
	c := exec.Command(rtk, "hook", "claude")
	c.Stdin = strings.NewReader(string(ev))
	out, err := c.Output()
	if err != nil {
		return ""
	}
	var r struct {
		H struct {
			U struct {
				Command string `json:"command"`
			} `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	_ = json.Unmarshal(out, &r)
	return r.H.U.Command
}
