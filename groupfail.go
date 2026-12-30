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
	raw                 string // the reason with its numbers
	file                string // Jest writes it once, before its failures
	lines               []string
	varied              bool     // the others have other numbers in the error
	others              []string // names of more tests with this error
}

var (
	// the first line of each failure, in the reports of testreport.go
	blockNameRe = regexp.MustCompile(failedNameRe.String() + `|^✖ .*[^:]$|^---- .+ stdout ----$`)
	numberedRe  = regexp.MustCompile(`^\s{0,4}\d+\) \S`)
	// what comes after the failures
	totalsRe      = regexp.MustCompile(`^(Tests|Test Suites|Snapshots|Time):\s|^\s*(Test Files|Tests|Duration)\s+\d|^=+ .* in [\d.]+s|^ℹ (tests|pass|fail) |^\d+ examples?, |^FAILED \(|^Ran \d+ tests? |^test result: |^error: test failed`)
	afterTotalsRe = regexp.MustCompile(`^=+ .* in [\d.]+s|^test result: `) // the summary is over
	summaryLineRe = regexp.MustCompile(`^(FAILED|ERROR|SKIPPED|XFAIL|XPASS) |^rspec |^    \S|^$|^\s*#`)
	codeRe        = regexp.MustCompile(`^\s*(at |>?\s*\d+ \||#\s|❯ |note: run with|stack backtrace:)`)
	summaryRe     = regexp.MustCompile(`^=+ short test summary info =+$|^failures:$|^Failed examples:$`)
	separatorRe   = regexp.MustCompile(`^[=\-─⎯\s]*$`)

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
	file, others := "", 0
	ended := false                     // the totals came after the last failure
	for i := 1; i < len(report); i++ { // the first line is our title
		l := report[i].text
		special := startsSpecial(l) // most lines are not
		switch {
		case special && (totalsRe.MatchString(l) || goPkgEndRe.MatchString(l)):
			tail, ended = append(tail, l), len(all) > 0
			if afterTotalsRe.MatchString(l) {
				summary = false
			}
		case special && summaryRe.MatchString(l) && len(all) > 0:
			summary = true // the same failures again, one line each
		case summary && summaryLineRe.MatchString(l):
		case l == "FAIL" && len(all) > 0: // go test, before the line of the package
		case summary || ended && !blockNameRe.MatchString(l):
			if l != "" { // another program printed it
				others += len(l) + 1
			}
			tail = append(tail, l)
		case special && strings.HasPrefix(strings.TrimSpace(l), "FAIL ") && strings.HasPrefix(nextText(report, i), "●"):
			file = l
		case special && blockNameRe.MatchString(l):
			f := &failure{name: strings.TrimSuffix(strings.Trim(l, " _-✖●"), " stdout"), file: file, lines: []string{l}}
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
			all, ended = append(all, f), false // go test has totals after each package
		case len(all) == 0:
			if !special || !summaryRe.MatchString(l) {
				head = append(head, l)
			}
		default:
			f := all[len(all)-1]
			f.lines = append(f.lines, l)
		}
	}
	if len(all) < 3 || others > limit/4 {
		return "", false
	}
	for _, f := range all {
		f.explain()
	}
	// with every name, and every number of the errors, when there is room
	text, whole := printGroups(groupBy(all, false), head, tail, len(all), limit, 100)
	if !whole {
		groups := groupBy(all, true)
		if text, whole = printGroups(groups, head, tail, len(all), limit, 100); !whole {
			text, _ = printGroups(groups, head, tail, len(all), limit, 5)
		}
	}
	return text, true
}

// nextText is the first line with text after line i.
func nextText(report []item, i int) string {
	for _, it := range report[i+1:] {
		if t := strings.TrimSpace(it.text); t != "" {
			return t
		}
	}
	return ""
}

// groupBy puts together the failures with the same reason, whatever numbers it
// has if anyNumber is set.
func groupBy(all []*failure, anyNumber bool) []*failure {
	var groups []*failure
	seen := map[string]*failure{}
	var same []string // Vitest writes the tests with one error in a row, and then the error
	for i, f := range all {
		if len(f.lines) == 1 && i+1 < len(all) && strings.HasPrefix(strings.TrimSpace(f.lines[0]), "FAIL ") {
			same = append(same, f.name)
			continue
		}
		key := f.raw
		if anyNumber {
			key = numRe.ReplaceAllString(key, "#")
		}
		g := seen[key]
		if g == nil {
			copied := *f
			g = &copied
			seen[key] = g
			groups = append(groups, g)
		} else {
			g.others = append(g.others, f.name)
			g.varied = g.varied || g.raw != f.raw
		}
		g.others, same = append(g.others, same...), nil
	}
	sort.SliceStable(groups, func(i, j int) bool { return len(groups[i].others) > len(groups[j].others) })
	return groups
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
	var more []string // what follows the first line: the values that differ
	reading := false
	for i, l := range f.lines[1:] {
		if i > 40 && f.reason != "" && !traceback {
			break
		}
		t := strings.TrimSpace(l)
		if f.where == "" && !libraryRe.MatchString(l) {
			f.where = placeRe.FindString(l)
		}
		if reading && t != "" {
			if len(more) == 12 || codeRe.MatchString(l) || placeRe.MatchString(l) || strings.HasPrefix(f.reason, "E  ") != strings.HasPrefix(l, "E  ") {
				reading = false
			} else {
				more = append(more, strings.TrimSpace(strings.TrimPrefix(t, "E  ")))
			}
		}
		switch {
		case separatorRe.MatchString(l) || rustRe.MatchString(t) || strings.Contains(f.name, strings.TrimSuffix(t, ":")):
		case strings.HasPrefix(t, "Traceback (most recent"):
			traceback = true
		case strings.HasPrefix(l, "E  "): // pytest
			if !strings.HasPrefix(f.reason, "E  ") {
				f.reason, more, reading = l, nil, true
			}
		case traceback && pyErrorRe.MatchString(l):
			f.reason, more, reading = l, nil, false
		case f.reason == "" && !traceback:
			f.reason, reading = l, true
		}
	}
	f.reason = strings.TrimSpace(strings.TrimPrefix(locationRe.ReplaceAllString(f.reason, ""), "E  "))
	f.raw = anyPathRe.ReplaceAllString(strings.Join(append([]string{f.reason}, more...), " "), "/")
	f.reason = strings.Join(append([]string{f.reason}, more...), " ")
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
		if g.file != "" {
			full = append(full, g.file)
		}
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
			this := "this error"
			if g.varied {
				this = "this error, with other numbers"
			}
			full = append(full, fmt.Sprintf("  >> %d %s with %s: %s", n, more, this, shortenLine(list, names*100)))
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
