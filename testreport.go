package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Test tools end with a report of what failed. When a long output has one, the
// report is what the agent needs: everything before it is the list of tests
// that passed. testReport keeps the report and gives up (ok=false) when the
// output is not clearly from one finished run, so nothing unusual is lost.

type reportStyle struct {
	start pattern // first line of the report
	done  pattern // a line that only a finished run with failures prints
}

// pattern is a regexp with a text that every match has: looking for the text
// first makes long outputs much faster.
type pattern struct {
	has string
	re  *regexp.Regexp
}

func (p pattern) match(l string) bool { return strings.Contains(l, p.has) && p.re.MatchString(l) }

func pat(has, re string) pattern { return pattern{has, regexp.MustCompile(re)} }

var mochaStyle = reportStyle{pat(" passing (", `^\s+\d+ passing \(\S+\)$`), pat(" failing", `^\s+\d+ failing$`)}

var reportStyles = []reportStyle{
	mochaStyle,
	// pytest
	{pat("==", `^=+ (FAILURES|ERRORS) =+$`), pat("==", `^=+ .*\d+ (failed|errors?)\b.* in [\d.]+s.*=+$`)},
	// Jest, only when it repeats the failures at the end
	{pat("Summary of all failing tests", `^Summary of all failing tests$`), pat("Tests: ", `^Tests:\s+\d+ failed`)},
	// Vitest
	{pat("Failed ", `^\s*⎯+\s*Failed (Tests|Suites) \d+\s*⎯+`), pat("Test Files", `^\s*Test Files\s+\d+ failed`)},
	// node --test
	{pat("✖ failing tests:", `^✖ failing tests:$`), pat("ℹ fail ", `^ℹ fail [1-9]\d*$`)},
	// RSpec
	{pat("Failures:", `^Failures:$`), pat(" example", `^\d+ examples?, [1-9]\d* failures?`)},
	// PHPUnit
	{pat("There w", `^There (was|were) \d+ (failure|error)s?:$`), pat("Tests: ", `^Tests: \d+, .*(Failures|Errors): \d+`)},
	// cargo test
	{pat("failures:", `^failures:$`), pat("test result: FAILED", `^test result: FAILED\. \d+ passed; [1-9]\d* failed`)},
	// Python unittest
	{pat(": ", `^(FAIL|ERROR): \w+ \(.+\)$`), pat("FAILED (", `^FAILED \((failures|errors)=\d+`)},
}

// passedRe are the totals that a finished run without failures prints.
var passedRe = []pattern{
	mochaStyle.start,
	pat(" passed", `^=+ \d+ passed\b.* in [\d.]+s.*=+$`),             // pytest
	pat(" passed, ", `^Tests:\s+(\d+ \w+, )*\d+ passed, \d+ total$`), // Jest
	pat("Test Files", `^\s*Test Files\s+\d+ passed`),                 // Vitest
	pat("ℹ tests ", `^ℹ tests \d+$`),                                 // node --test
}

var (
	// the line that names each failed test in a report
	failedNameRe = regexp.MustCompile(`^\s{0,4}\d+\) \S|^_{3,} .+ _{3,}$|^\s*●\s|--- FAIL: |^FAILED |^\s*FAIL\s|^(FAIL|ERROR): `)

	failRe = regexp.MustCompile(`(?i)\b([1-9]\d* (failed|failing|errors?)|fail [1-9]\d*)\b`)

	warnRe = regexp.MustCompile(`(?i)\bwarn(ing)?s?\b|deprecat`)

	goHeaderRe = regexp.MustCompile(`=== (RUN|PAUSE|CONT|NAME)\s+(\S+)$`)
	goResultRe = regexp.MustCompile(`--- (PASS|FAIL|SKIP|BENCH): (\S+)`)
	goPkgRe    = regexp.MustCompile(`^(ok\s+\S|FAIL(\s|$)|\?\s+\S|PASS$|coverage:|#\s|exit status )`)
	goPkgEndRe = regexp.MustCompile(`^(ok  |FAIL|\?   )\t\S`)
	goBuildRe  = regexp.MustCompile(`^# \S|^FAIL\t.*\[(build|setup) failed\]`)
	goCrashRe  = regexp.MustCompile(`^(panic:|fatal error:|SIG[A-Z]+|WARNING: DATA RACE|\*\*\* Test killed|goroutine \d+)`)
)

// fewest lines worth replacing with a marker
const minReportCut = 30

func testReport(lines []string, ran origin) (report []item, failed, ok bool) {
	ran.Several = ran.Several || scriptOfSeveral(lines)
	keep, title, ok := goTestReport(lines)
	failed = !strings.HasPrefix(title, "go test: all passed")
	if !ok {
		failed = true
		if keep, title, ok = goPlainReport(lines, ran); !ok {
			keep, title, ok = finalReport(lines, ran)
		}
	}
	if !ok {
		keep, title, ok = passedReport(lines, ran)
		failed = false
	}
	if ran.Failed && !failed {
		return nil, false, false // something went wrong: "passed" would hide it
	}
	if !ok {
		return nil, false, false
	}
	// The first line says what this is and that nothing about the failures is
	// missing: an agent that reads "omitted" runs the tests again to be sure.
	out := []item{{text: title, orig: 1}}
	dropped := 0
	for i, l := range lines {
		switch {
		case !keep[i]:
			dropped++
		case l != "" || out[len(out)-1].text != "":
			out = append(out, item{text: l, orig: i + 1, src: l})
		}
	}
	for out[len(out)-1].text == "" {
		out = out[:len(out)-1]
	}
	return out, failed, failed || dropped >= minReportCut
}

func finalReport(lines []string, ran origin) ([]bool, string, bool) {
	for _, s := range reportStyles {
		start, starts, done := -1, 0, 0
		for i, l := range lines {
			if s.start.match(l) {
				starts++
				if start < 0 {
					start = i
				}
			}
			if start >= 0 && s.done.match(l) {
				done++
			}
		}
		if start < 0 || done == 0 {
			continue
		}
		if done > 1 || starts > 1 && s == mochaStyle {
			return nil, "", false // several runs in one output
		}
		keep := make([]bool, len(lines))
		for i := start; i < len(lines); i++ {
			keep[i] = true
		}
		about, ok := beforeReport(lines, start, keep, ran)
		if !ok {
			return nil, "", false
		}
		return keep, "Complete report of the failed tests" + about + ":", true
	}
	return nil, "", false
}

// goTestReport handles go test -v, where each test prints its own block.
func goTestReport(lines []string) (keep []bool, title string, ok bool) {
	if !someLine(lines, "--- PASS: ") {
		return nil, "", false
	}
	owner := make([]string, len(lines)) // the test that printed each line
	failed := map[string]bool{}
	cur, passed := "", 0
	for i, l := range lines {
		if goCrashRe.MatchString(l) {
			return nil, "", false
		}
		if m := goHeaderRe.FindStringSubmatch(l); m != nil {
			cur = m[2]
		} else if m := goResultRe.FindStringSubmatch(l); m != nil {
			cur = m[2]
			if m[1] == "FAIL" {
				failed[cur] = true
			} else if m[1] == "PASS" {
				passed++
			}
		} else if goPkgRe.MatchString(l) {
			cur = ""
		}
		owner[i] = cur
	}
	if passed < 10 || len(failed) == 0 && !mostlyPassed(lines) {
		return nil, "", false
	}
	keep = make([]bool, len(lines))
	packages := 0
	for i, l := range lines {
		switch {
		case goPkgEndRe.MatchString(l):
			packages++
			keep[i] = l[0] == 'F'
			ok = ok || l[0] == 'o'
		case owner[i] == "":
			keep[i] = l != "FAIL" && l != "PASS" && l != "" && !strings.HasPrefix(l, "go: downloading ")
		case failed[owner[i]]:
			keep[i] = !goHeaderRe.MatchString(l)
		}
	}
	if len(failed) == 0 {
		skipped := 0
		for i, l := range lines {
			if packages <= 20 && goPkgEndRe.MatchString(l) {
				keep[i] = true // its time and coverage
			}
			if m := goResultRe.FindStringSubmatch(l); m != nil && m[1] == "SKIP" {
				keep[i] = true
				skipped++
			} else if l == "FAIL" {
				return nil, "", false // something else went wrong
			}
		}
		return keep, fmt.Sprintf("go test: all passed, %d tests, %d skipped, packages: %d.", passed, skipped, packages), ok
	}
	return keep, fmt.Sprintf("go test: %d failed, %d passed, packages: %d. All that the failed ones printed:", len(failed), passed, packages), true
}

// goPlainReport handles a failed go test without -v. The failed tests say what
// happened; the rest is what all the tests of those packages printed.
func goPlainReport(lines []string, ran origin) (keep []bool, title string, ok bool) {
	if !someLine(lines, "--- FAIL: ") {
		return nil, "", false
	}
	keep = make([]bool, len(lines))
	failed, packages, broken, next := 0, 0, 0, 0
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		switch {
		case goCrashRe.MatchString(l) || goHeaderRe.MatchString(l) || goBuildRe.MatchString(l):
			return nil, "", false
		case strings.HasPrefix(l, "--- FAIL: "):
			failed++
			for j := max(next, i-6); j < i; j++ {
				keep[j] = true // the failed test may have printed it
			}
			keep[i] = true
			for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], "    ") || lines[i+1] == "" && i+2 < len(lines) && strings.HasPrefix(lines[i+2], "    ")) {
				i++
				keep[i] = true
			}
			next = i + 1
		case goPkgEndRe.MatchString(l):
			packages++
			if l[0] == 'F' {
				broken++
				keep[i] = true
			}
			next = i + 1
		case strings.HasPrefix(l, "coverage: "):
			keep[i] = true
		}
	}
	if failed == 0 || broken == 0 {
		return nil, "", false
	}
	// after the last package, it is another program
	last := next - 1
	for i := last + 1; i < len(lines); i++ {
		keep[i] = keep[i] || lines[i] != "FAIL"
	}
	if problems := foreign(lines[:last], keep); problems < 0 || problems > 8 {
		return nil, "", false
	} else if problems > 0 {
		for i, l := range lines[:last] {
			keep[i] = keep[i] || isProblem(l)
		}
	}
	rest := "what the tests printed as they ran"
	if ran.Several && !keepOthers(lines[:last], keep) {
		rest = "what the tests and the other commands printed"
	}
	return keep, fmt.Sprintf("go test: %d failed, in %d of %d packages. All that the failed ones reported (the other lines are %s):", failed, broken, packages, rest), true
}

func someLine(lines []string, has string) bool {
	for _, l := range lines {
		if strings.Contains(l, has) {
			return true
		}
	}
	return false
}

// passedReport handles a finished run where nothing failed.
func passedReport(lines []string, ran origin) ([]bool, string, bool) {
	total := -1
	for i, l := range lines {
		for _, re := range passedRe {
			if re.match(l) {
				if total >= 0 {
					return nil, "", false // several runs in one output
				}
				total = i
			}
		}
	}
	if total < 0 || len(lines)-total > 40 || !mostlyPassed(lines[:total]) {
		return nil, "", false
	}
	keep := make([]bool, len(lines))
	for i, n := 0, 0; i < total; i++ {
		if isImportant(lines[i]) {
			// a few warnings are kept; with any error, "passed" could mislead
			if n++; n > 8 || !warnRe.MatchString(lines[i]) {
				return nil, "", false
			}
			keep[i] = true
		}
	}
	for i := total; i < len(lines); i++ {
		if failRe.MatchString(lines[i]) || isImportant(lines[i]) && !warnRe.MatchString(lines[i]) {
			return nil, "", false
		}
		keep[i] = true
	}
	if ran.Several && !keepOthers(lines[:total], keep) {
		return keep, fmt.Sprintf("The tests passed (the %d lines before the totals are the run itself and what the other commands printed):", total), true
	}
	return keep, fmt.Sprintf("The tests passed (the %d lines before the totals are the run itself):", total), true
}

// mostlyPassed: the lines are the list of tests, not something that the agent
// made them print.
func mostlyPassed(lines []string) bool {
	pass, other := 0, 0
	for _, l := range lines {
		if passRe.MatchString(l) {
			pass++
		} else if strings.TrimSpace(l) != "" {
			other++
		}
	}
	return pass >= 20 && pass >= other
}
