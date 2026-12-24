package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// When a lot of tests fail, most of them usually fail for the same reason: a
// database that is not there, a port that can't be opened. groupFailures puts
// those together, so every different error fits in the report.

type failure struct {
	name, reason, where string
	lines               []string
	others              []string // names of more tests with this error
}

var (
	// the first line of each failure, in the reports of testreport.go
	blockNameRe = regexp.MustCompile(failedNameRe.String() + `|^✖ .*[^:]$|^---- .+ stdout ----$`)
	numberedRe  = regexp.MustCompile(`^\s{0,4}\d+\) \S`)
	// what comes after the failures
	totalsRe    = regexp.MustCompile(`^(Tests|Test Suites|Snapshots|Time):\s|^\s*(Test Files|Tests|Duration)\s+\d|^=+ .* in [\d.]+s|^ℹ (tests|pass|fail) |^\d+ examples?, |^FAILED \(|^Ran \d+ tests? |^test result: |^error: test failed`)
	summaryRe   = regexp.MustCompile(`^=+ short test summary info =+$|^failures:$|^Failed examples:$`)
	separatorRe = regexp.MustCompile(`^[=\-─⎯\s]*$`)

	placeRe    = regexp.MustCompile(`[\w@.\-/\\]+\.\w+:\d+(:\d+)?`)
	libraryRe  = regexp.MustCompile(`node_modules|site-packages|node:|/usr/lib|/rustc/`)
	locationRe = regexp.MustCompile(`^\s*[\w./\\-]+\.\w+:\d+(:\d+)?:\s*`)
	anyPathRe  = regexp.MustCompile(`(/[\w.@+-]+){2,}`)
	pyErrorRe  = regexp.MustCompile(`^[\w.]*(Error|Exception|Exit|Interrupt)\b`)
	rustRe     = regexp.MustCompile(`^thread '.*' .*panicked at .*:$`)
)

// groupFailures returns ok=false when there is nothing to group.
func groupFailures(report []item, limit int) (string, bool) {
	var head, tail []string
	var all []*failure
	summary := false
	for i := 1; i < len(report); i++ { // the first line is our title
		l := report[i].text
		special := startsSpecial(l) // most lines are not
		switch {
		case special && totalsRe.MatchString(l):
			tail = append(tail, l)
		case special && summaryRe.MatchString(l) && len(all) > 0:
			summary = true // the same failures again, one line each
		case summary:
		case special && blockNameRe.MatchString(l):
			f := &failure{name: strings.TrimSuffix(strings.Trim(l, " _-✖●"), " stdout"), lines: []string{l}}
			if numberedRe.MatchString(l) { // Mocha writes the suites and the test in several lines
				for n := 0; n < 5 && i+1 < len(report) && !strings.HasSuffix(l, ":"); n++ {
					next := report[i+1].text
					if next == "" || strings.HasPrefix(next, "     ") != strings.HasPrefix(next, "       ") {
						break
					}
					i++
					l = next
					f.name += " " + strings.TrimSpace(l)
					f.lines = append(f.lines, l)
				}
			}
			all = append(all, f)
		case len(all) == 0:
			if !special || !summaryRe.MatchString(l) {
				head = append(head, l)
			}
		default:
			f := all[len(all)-1]
			f.lines = append(f.lines, l)
		}
	}
	if len(all) < 3 {
		return "", false
	}
	var groups []*failure
	seen := map[string]*failure{}
	for _, f := range all {
		f.explain()
		key := numRe.ReplaceAllString(anyPathRe.ReplaceAllString(f.reason, "/"), "#")
		if g := seen[key]; g != nil {
			g.others = append(g.others, f.name)
			continue
		}
		seen[key] = f
		groups = append(groups, f)
	}
	sort.SliceStable(groups, func(i, j int) bool { return len(groups[i].others) > len(groups[j].others) })
	// with every name when there is room for them
	text, whole := printGroups(groups, head, tail, len(all), limit, 100)
	if !whole {
		text, _ = printGroups(groups, head, tail, len(all), limit, 5)
	}
	return text, true
}

// startsSpecial is a quick check that blockNameRe, totalsRe and summaryRe need.
func startsSpecial(l string) bool {
	t := strings.TrimLeft(l, " \t")
	if t == "" {
		return false
	}
	return t[0] >= 0x80 || strings.IndexByte("0123456789=_-TSDFERtfe", t[0]) >= 0
}

// explain finds the reason of a failure and the line of the user's code.
func (f *failure) explain() {
	f.name = strings.TrimSuffix(f.name, ":")
	traceback := false
	for i, l := range f.lines[1:] {
		if i > 40 && f.reason != "" && !traceback {
			break
		}
		t := strings.TrimSpace(l)
		if f.where == "" && !libraryRe.MatchString(l) {
			f.where = placeRe.FindString(l)
		}
		switch {
		case separatorRe.MatchString(l) || rustRe.MatchString(t) || strings.Contains(f.name, strings.TrimSuffix(t, ":")):
		case strings.HasPrefix(t, "Traceback (most recent"):
			traceback = true
		case strings.HasPrefix(l, "E  "): // pytest
			if !strings.HasPrefix(f.reason, "E  ") {
				f.reason = l
			}
		case traceback && pyErrorRe.MatchString(l):
			f.reason = l
		case f.reason == "" && !traceback:
			f.reason = l
		}
	}
	f.reason = strings.TrimSpace(strings.TrimPrefix(locationRe.ReplaceAllString(f.reason, ""), "E  "))
}

// printGroups says if every error got its example, with the names of the other
// tests that have it.
func printGroups(groups []*failure, head, tail []string, total, limit, names int) (text string, whole bool) {
	var out []string
	size := 0
	whole = true
	add := func(lines ...string) {
		for _, l := range lines {
			if l == "" && (len(out) == 0 || out[len(out)-1] == "") {
				continue
			}
			out = append(out, l)
			size += len(l) + 1
		}
	}
	add(fmt.Sprintf("%d failed tests with %d different errors. The first test with each error is complete:", total, len(groups)))
	add(head...)
	for _, l := range tail {
		size += len(l) + 1
	}
	// a line for every error, and a full example while there is room
	line := func(g *failure) string {
		s := "· " + shortenLine(g.name, 160) + ": " + shortenLine(g.reason, 200)
		if g.where != "" && !strings.Contains(s, g.where) {
			s += " (" + g.where + ")"
		}
		if n := len(g.others); n > 0 {
			s += fmt.Sprintf(" [and %d more]", n)
		}
		return s
	}
	rest := 0
	for _, g := range groups {
		rest += len(line(g)) + 1
	}
	short := 0
	for i, g := range groups {
		rest -= len(line(g)) + 1
		full := []string{""}
		for j, l := range g.lines {
			if j == 25 {
				full = append(full, fmt.Sprintf("     … %d more lines", len(g.lines)-j))
				break
			}
			full = append(full, shortenLine(l, 400))
		}
		if n := len(g.others); n > 0 {
			list := strings.Join(g.others[:min(n, names)], " · ")
			if n > names {
				list += " · …"
				whole = false
			}
			more := "more tests fail"
			if n == 1 {
				more = "more test fails"
			}
			full = append(full, fmt.Sprintf("  >> %d %s with this error: %s", n, more, shortenLine(list, names*100)))
		}
		cost := 0
		for _, l := range full {
			cost += len(l) + 1
		}
		room := limit - size - min(rest, limit/3)
		switch {
		case short == 0 && cost <= room:
			add(full...)
		case len(line(g)) < limit-size-60:
			whole = false
			if short++; short == 1 {
				add("", "One line for each of the others:")
			}
			add(line(g))
		default:
			add(fmt.Sprintf("… and %d more errors", len(groups)-i))
			add(tail...)
			return strings.Join(out, "\n"), false
		}
	}
	add(tail...)
	return strings.Join(out, "\n"), whole
}
