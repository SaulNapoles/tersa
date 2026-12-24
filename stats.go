package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const noProject = "(no project)"

// usageFile has one line for each shortened output.
func usageFile() string { return filepath.Join(homeDir(), "usage.log") }

// tempUsageFile is where a sandbox lets tersa write them. It doesn't end in
// .log because pruneDir deletes those.
func tempUsageFile() string { return filepath.Join(tempStoreDir(), "usage.txt") }

func openUsage(file string) (*os.File, error) {
	if file == tempUsageFile() && !privateDir(filepath.Dir(file)) {
		return nil, os.ErrPermission
	}
	_ = os.MkdirAll(filepath.Dir(file), 0o700)
	return os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}

// collectUsage moves the lines written inside a sandbox to the usual file. The
// hooks and `tersa stats` call it: they run outside.
func collectUsage() {
	temp := tempUsageFile()
	if !fileExists(temp) {
		return
	}
	f, err := openUsage(usageFile())
	if err != nil {
		return
	}
	defer f.Close()
	mine := fmt.Sprintf("%s.%d", temp, os.Getpid())
	if os.Rename(temp, mine) != nil {
		return // another tersa is doing it
	}
	if data, err := os.ReadFile(mine); err == nil {
		_, _ = f.Write(data)
	}
	_ = os.Remove(mine)
}

// projectName is the name stats use for a folder: the name of the git
// repository it belongs to, or the folder's own name outside a repository.
func projectName(dir string) string {
	if dir == "" {
		return noProject
	}
	dir = filepath.Clean(dir)
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return sanitizeProject(filepath.Base(d))
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return sanitizeProject(filepath.Base(dir))
}

func sanitizeProject(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s))
	if s == "" || s == "." || s == string(filepath.Separator) {
		return noProject
	}
	return s
}

type statLine struct{ outputs, orig, out int }

func (a statLine) saved() int {
	if a.out > a.orig {
		return 0
	}
	return a.orig - a.out
}

type stats struct {
	total     statLine
	byProject map[string]*statLine
	calls     map[string]int // tool calls per tool name
	callsBy   map[string]map[string]int
}

// parseStats reads usage.log lines: "time event orig out [project]".
// Lines from older versions have no project.
func parseStats(data []byte) stats {
	st := stats{byProject: map[string]*statLine{}, calls: map[string]int{}, callsBy: map[string]map[string]int{}}
	for _, l := range strings.Split(string(data), "\n") {
		f := strings.Fields(l)
		if len(f) < 4 {
			continue
		}
		orig, err1 := strconv.Atoi(f[2])
		out, err2 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil {
			continue
		}
		project := noProject
		if len(f) > 4 {
			project = strings.Join(f[4:], " ")
		}
		if orig == 0 && out == 0 { // a tool call, not a compaction
			st.calls[f[1]]++
			if st.callsBy[project] == nil {
				st.callsBy[project] = map[string]int{}
			}
			st.callsBy[project][f[1]]++
			continue
		}
		p := st.byProject[project]
		if p == nil {
			p = &statLine{}
			st.byProject[project] = p
		}
		for _, a := range []*statLine{&st.total, p} {
			a.outputs++
			a.orig += orig
			a.out += out
		}
	}
	return st
}

func describe(a statLine) string {
	noun := "outputs"
	if a.outputs == 1 {
		noun = "output"
	}
	if a.out > a.orig { // the agent would have shown only the start and the name of a file
		return fmt.Sprintf("%d %s · %d → %d chars: more than a preview, so that nobody has to open the whole file", a.outputs, noun, a.orig, a.out)
	}
	return fmt.Sprintf("%d %s · %d → %d chars (%.0f%% smaller) · ≈ %d tokens saved",
		a.outputs, noun, a.orig, a.out, pct(a.orig, a.out), a.saved()/4)
}

// formatStats prints the total and one line per project (most saved first),
// or a single project when only is set.
func formatStats(st stats, only string) string {
	var b strings.Builder
	if only != "" {
		for name, p := range st.byProject {
			if strings.EqualFold(name, only) {
				fmt.Fprintf(&b, "%s: %s\n", name, describe(*p))
				for tool, n := range st.callsBy[name] {
					fmt.Fprintf(&b, "  %s calls: %d\n", tool, n)
				}
				return b.String()
			}
		}
		names := make([]string, 0, len(st.byProject))
		for name := range st.byProject {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintf(&b, "No savings recorded for %q yet.", only)
		if len(names) > 0 {
			fmt.Fprintf(&b, " Projects with data: %s.", strings.Join(names, ", "))
		}
		b.WriteString("\n")
		return b.String()
	}
	if st.total.outputs == 0 && len(st.calls) == 0 {
		return "No data yet.\n"
	}
	fmt.Fprintf(&b, "Total: %s\n", describe(st.total))
	if len(st.byProject) > 0 {
		names := make([]string, 0, len(st.byProject))
		width := 0
		for name := range st.byProject {
			names = append(names, name)
			if len(name) > width {
				width = len(name)
			}
		}
		sort.Slice(names, func(i, j int) bool {
			si, sj := st.byProject[names[i]].saved(), st.byProject[names[j]].saved()
			if si != sj {
				return si > sj
			}
			return names[i] < names[j]
		})
		b.WriteString("\nBy project:\n")
		for _, name := range names {
			fmt.Fprintf(&b, "  %-*s  %s\n", width, name, describe(*st.byProject[name]))
		}
	}
	if len(st.calls) > 0 {
		tools := make([]string, 0, len(st.calls))
		for t := range st.calls {
			tools = append(tools, t)
		}
		sort.Strings(tools)
		parts := make([]string, 0, len(tools))
		for _, t := range tools {
			parts = append(parts, fmt.Sprintf("%s %d", t, st.calls[t]))
		}
		fmt.Fprintf(&b, "\nMCP tool calls: %s\n", strings.Join(parts, " · "))
	}
	b.WriteString("\nCompared with what the agent itself would have shown, which is already cut when an output is very long.\nTokens are estimated as characters / 4. Each saved token is also not re-sent on every later turn.\n")
	return b.String()
}
