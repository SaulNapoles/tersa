package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Compilers and linters print one line for each problem, and the same message
// again and again: renaming a field can give 200 errors with one text. Here
// each message is written once, with all its positions.

type problem struct {
	file, pos string   // pos is line:column, or only the line
	text      string   // severity, message and rule
	detail    []string // indented lines that explain it
	code      []string // the source code that some tools print under it
}

var (
	// tsc, MSBuild: src/a.ts(3,7): error TS2322: Type…
	parenRe = regexp.MustCompile(`^\s*(\S.*?)\((\d+)(?:,(\d+))?(?:,\d+)*\)\s?: (?:fatal )?((?:error|warning|info)\b.*)$`)
	// gcc, clang, go vet, mypy, ruff, flake8, pylint, tsc --pretty: a.go:3:7: message
	colonRe = regexp.MustCompile(`^(?:vet: )?((?:[A-Za-z]:)?[^\s:()'"][^:()'"]*\.\w+):(\d+)(?::(\d+))?(?::| -) (\S.*)$`)
	saysRe  = regexp.MustCompile(`^(?:fatal )?(error|warning|note|info)\b|^[A-Z]{1,4}\d{2,5}\b`)
	// ESLint: the file in one line and its problems below
	rowRe  = regexp.MustCompile(`^\s+(\d+):(\d+)\s+(error|warning)\s+(\S.*)$`)
	fileRe = regexp.MustCompile(`^(?:[A-Za-z]:)?[^\s:][^:]*\.\w+$`)
	ruleRe = regexp.MustCompile(`\s{2,}(\S+)$`)

	underRe  = regexp.MustCompile(`^\s*(\d+ )?[|\s]*[\^~][\^~\s|]*$`) // ^~~~ under the code
	numbered = regexp.MustCompile(`^\d+(\s|$)`)
	// lines that only say where the next problem is
	whereRe   = regexp.MustCompile(`^# \S+( \[.*\])?$|^In file included from |^\s+from \S+:\d+|: (In|At) [\w ]+|: At top level:$|^\d+ (errors?|warnings?)\b.* generated\.$`)
	tableRe   = regexp.MustCompile(`^Errors  Files$|^\s+\d+  \S+:\d+$`) // tsc --pretty ends with a count for each file
	projectRe = regexp.MustCompile(` \[[^\]]+proj(::[^\]]*)?\]$`)
)

func parseProblem(l string) (problem, bool) {
	if m := parenRe.FindStringSubmatch(l); m != nil {
		return problem{file: m[1], pos: position(m[2], m[3]), text: projectRe.ReplaceAllString(m[4], "")}, true
	}
	if m := colonRe.FindStringSubmatch(l); m != nil && (m[3] != "" && !strings.HasSuffix(m[1], ".log") || saysRe.MatchString(m[4])) {
		return problem{file: m[1], pos: position(m[2], m[3]), text: m[4]}, true
	}
	return problem{}, false
}

func position(line, column string) string {
	if column == "" {
		return line
	}
	return line + ":" + column
}

// readProblems returns the problems of an output and what else it says, with
// how many of the other lines are left out. ok=false: it is something else.
func readProblems(lines []string) (all []problem, others []string, dropped int, ok bool) {
	file := ""
	seen := map[string]bool{}
	inside := false // the lines below a problem are about it
	for i, l := range lines {
		if m := rowRe.FindStringSubmatch(l); m != nil && file != "" {
			text := m[4]
			if r := ruleRe.FindStringSubmatch(text); r != nil {
				text = strings.TrimRight(text[:len(text)-len(r[0])], " ") + " (" + r[1] + ")"
			}
			all = append(all, problem{file: file, pos: m[1] + ":" + m[2], text: m[3] + " " + text})
			inside = false
			continue
		}
		if p, is := parseProblem(l); is {
			file = ""
			if key := p.file + ":" + p.pos + p.text; seen[key] { // MSBuild says everything twice
				inside = false
				continue
			} else {
				seen[key] = true
			}
			all = append(all, p)
			inside = true
			continue
		}
		switch {
		case l == "" || tableRe.MatchString(l):
		case whereRe.MatchString(l):
			inside = false
		case fileRe.MatchString(l) && i+1 < len(lines) && rowRe.MatchString(lines[i+1]):
			file, inside = l, false
		case inside && (l[0] == ' ' || l[0] == '\t' || numbered.MatchString(l) || i+1 < len(lines) && underRe.MatchString(lines[i+1])):
			p := &all[len(all)-1]
			p.detail = append(p.detail, l)
		default:
			inside = false
			others = append(others, l)
		}
	}
	if len(all) < 10 || len(others) > 10*len(all) {
		return nil, nil, 0, false
	}
	if len(others) > 12 { // a build names each file: only its errors and its end matter
		var kept []string
		for i, l := range others {
			if isImportant(l) || i >= len(others)-4 {
				kept = append(kept, l)
			}
		}
		if len(kept) > 12 {
			return nil, nil, 0, false
		}
		dropped, others = len(others)-len(kept), kept
	}
	for i := range all {
		for _, l := range all[i].detail {
			if underRe.MatchString(l) {
				all[i].code, all[i].detail = all[i].detail, nil
				break
			}
		}
	}
	return all, others, dropped, true
}

type problemGroup struct {
	problem
	files []string // in order of appearance
	at    map[string][]string
	count int
}

// problemReport says if the report has everything: it is complete when the
// position of every problem fits in limit.
func problemReport(lines []string, limit int) (text string, complete, ok bool) {
	all, others, dropped, ok := readProblems(lines)
	if !ok {
		return "", false, false
	}
	base := commonFolder(all)
	var groups []*problemGroup
	byText := map[string]*problemGroup{}
	files := map[string]bool{}
	kinds := map[string]int{}
	for _, p := range all {
		p.file = strings.TrimPrefix(p.file, base)
		files[p.file] = true
		kinds[kindOfProblem(p.text)]++
		key := p.text + "\n" + strings.Join(p.detail, "\n")
		g := byText[key]
		if g == nil {
			g = &problemGroup{problem: p, at: map[string][]string{}}
			byText[key] = g
			groups = append(groups, g)
		}
		if g.at[p.file] == nil {
			g.files = append(g.files, p.file)
		}
		g.at[p.file] = append(g.at[p.file], p.pos)
		g.count++
	}
	if len(groups)*4 > len(all)*3 {
		return "", false, false // almost every message is different: there is little to group
	}
	// errors first, and what happens once before what happens everywhere
	rank := map[string]int{"error": 0, "problem": 0, "warning": 1}
	sort.SliceStable(groups, func(i, j int) bool {
		a, aIs := rank[kindOfProblem(groups[i].text)]
		b, bIs := rank[kindOfProblem(groups[j].text)]
		if !aIs {
			a = 2
		}
		if !bIs {
			b = 2
		}
		if a != b {
			return a < b
		}
		return groups[i].count < groups[j].count
	})
	var counts []string
	for _, k := range []string{"error", "problem", "warning", "note"} {
		if n := kinds[k]; n > 0 {
			counts = append(counts, plural(n, k))
		}
	}
	title := fmt.Sprintf("%s in %s, %d different. Each one is here once, with ", strings.Join(counts, " and "), plural(len(files), "file"), len(groups))
	// all the positions, or as many as fit
	const every = 1 << 30
	for _, most := range []places{{every, every, true}, {10, 40, true}, {4, 40, false}, {2, 12, false}, {1, 5, false}, {1, 1, false}} {
		var b strings.Builder
		if b.WriteString(title); most.files == every {
			b.WriteString("every place where it happens (line:column):\n")
		} else {
			b.WriteString("the first places where it happens (line:column):\n")
		}
		if base != "" {
			b.WriteString("(paths start at " + base + ")\n")
		}
		for _, g := range groups {
			g.write(&b, most)
		}
		if dropped > 0 {
			fmt.Fprintf(&b, "… %d other lines, without errors …\n", dropped)
		}
		for _, l := range others {
			b.WriteString(shortenLine(l, 300) + "\n")
		}
		if b.Len() <= limit+1 {
			return strings.TrimRight(b.String(), "\n"), most.files == every && dropped == 0, true
		}
	}
	return "", false, false // too many different ones
}

// places is how many positions to write for each message.
type places struct {
	perFile, files int
	code           bool // and the source code of the first one
}

func (g *problemGroup) write(b *strings.Builder, most places) {
	b.WriteString(shortenLine(g.text, 400))
	if g.count > 1 {
		fmt.Fprintf(b, " [×%d]", g.count)
	}
	b.WriteByte('\n')
	for i, l := range g.detail {
		if i == 8 {
			fmt.Fprintf(b, "    … %d more lines\n", len(g.detail)-i)
			break
		}
		b.WriteString("  " + shortenLine(l, 300) + "\n")
	}
	if most.code && len(g.code) <= 6 {
		for _, l := range g.code {
			b.WriteString("  " + shortenLine(l, 200) + "\n")
		}
	}
	left := g.count
	for i, f := range g.files {
		if i > 0 {
			b.WriteString(" · ")
		} else {
			b.WriteString("  at ")
		}
		if i == most.files {
			fmt.Fprintf(b, "%d more in %s", left, plural(len(g.files)-i, "file"))
			break
		}
		at := g.at[f]
		left -= len(at)
		b.WriteString(f + " " + strings.Join(at[:min(len(at), most.perFile)], " "))
		if more := len(at) - most.perFile; more > 0 {
			fmt.Fprintf(b, " (+%d)", more)
		}
	}
	b.WriteByte('\n')
}

func kindOfProblem(text string) string {
	switch w, _, _ := strings.Cut(strings.TrimPrefix(text, "fatal "), " "); strings.TrimRight(w, ":") {
	case "error":
		return "error"
	case "warning":
		return "warning"
	case "note", "info":
		return "note"
	}
	return "problem"
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// commonFolder is the start that all the absolute paths share.
func commonFolder(all []problem) string {
	base := ""
	for i, p := range all {
		dir := p.file[:strings.LastIndexAny(p.file, `/\`)+1]
		if i == 0 {
			base = dir
		}
		for !strings.HasPrefix(dir, base) {
			base = base[:strings.LastIndexAny(base[:len(base)-1], `/\`)+1]
		}
		if len(base) < 10 { // relative paths, or nothing worth it
			return ""
		}
	}
	return base
}
