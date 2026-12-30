package main

import (
	"fmt"
	"regexp"
	"strings"
)

// One output can have what several programs printed: `mypy .; pytest`, or an
// npm script that runs a linter and then the tests. A report of the tests must
// not call "the run itself" what another program said.

// origin is what is known of a command besides its output.
type origin struct {
	Failed  bool // its exit code is not 0
	Several bool // it runs more than one program
}

// quietPrograms print nothing, or only what the agent wrote in the command.
var quietPrograms = []string{"", "cd", "pushd", "popd", "export", "unset", "set", "source", ".", "echo", "printf", "true", "exit", "sleep", "mkdir", "rm", "wait"}

// scriptRunners run a list of commands that somebody wrote in a file.
var scriptRunners = []string{"make", "gmake", "just", "task", "sh", "bash", "zsh", "tox", "nox", "pre-commit", "npm-run-all", "run-s", "run-p", "concurrently", "turbo", "nx", "lerna"}

// severalPrograms says if a command line runs more than one program that can
// print something of its own.
func severalPrograms(cmd string) bool {
	n := 0
	for _, seg := range segmentRe.Split(cmd, -1) {
		name, args := programOf(seg)
		silent := contains(args, "-s") || contains(args, "--silent")
		if silent && contains([]string{"npm", "pnpm", "yarn", "bun"}, name) { // it hides what the script runs
			return true
		}
		if contains(scriptRunners, name) || strings.HasSuffix(name, ".sh") {
			return true
		}
		if !contains(quietPrograms, name) && !strings.HasPrefix(name, "#") {
			n++
		}
	}
	return n > 1
}

// scriptNameRe: npm and pnpm print the name of the script and, in the next
// line, its command.
var scriptNameRe = regexp.MustCompile(`^> \S+@\S+ \S+`)

// scriptOfSeveral says if an npm script runs more than one program, from the
// lines that npm, pnpm, yarn or bun print before running it.
func scriptOfSeveral(lines []string) bool {
	scripts := 0
	for i, l := range lines {
		cmd, ok := strings.CutPrefix(l, "$ ")
		if scriptNameRe.MatchString(l) {
			if scripts++; scripts > 1 { // "pretest", or a script that calls others
				return true
			}
			if i+1 < len(lines) {
				cmd, ok = strings.CutPrefix(lines[i+1], "> ")
			}
		}
		if ok && severalPrograms(cmd) {
			return true
		}
	}
	return false
}

// progressRe: the run names a test that failed; the report has the rest.
var progressRe = regexp.MustCompile(`::.* (FAILED|ERROR)\b|^test .* \.\.\. FAILED$|\.\.\. (FAIL|ERROR)$|^\s*✖ .*\([\d.]+m?s\)$|\(FAILED - \d+\)$|\(\d+ tests? \| \d+ failed`)

func isProblem(l string) bool {
	if !strings.Contains(l, ":") {
		return false
	}
	_, ok := parseProblem(l)
	return ok || rowRe.MatchString(l)
}

// foreign counts the problems of a compiler or a linter among the lines that
// keep leaves out; -1 when there are the totals of other tests.
func foreign(lines []string, keep []bool) int {
	n := 0
	for i, l := range lines {
		if keep[i] {
			continue
		}
		if isTotal(l) {
			return -1
		}
		if isProblem(l) {
			n++
		}
	}
	return n
}

// isTotal: a finished run of tests, other than go test, prints this line.
func isTotal(l string) bool {
	for _, s := range reportStyles {
		if s.done.match(l) {
			return true
		}
	}
	for _, p := range passedRe {
		if p.match(l) {
			return true
		}
	}
	return false
}

// beforeReport marks what to keep of the lines before the report of the failed
// tests and says what the others are. ok=false: they are not only the run.
func beforeReport(lines []string, start int, keep []bool, ran origin) (about string, ok bool) {
	if start == 0 {
		return "", true
	}
	inReport := map[string]bool{}
	for _, l := range lines[start:] {
		inReport[strings.TrimSpace(l)] = true
	}
	var errors []int
	problems := 0
	for i, l := range lines[:start] {
		// node --test prints its totals before the report
		if goPkgEndRe.MatchString(l) || isTotal(l) && !strings.HasPrefix(l, "ℹ ") {
			return "", false
		}
		if isImportant(l) && !progressRe.MatchString(l) && !inReport[strings.TrimSpace(l)] {
			errors = append(errors, i)
			if isProblem(l) {
				problems++
			}
		}
	}
	const most = 8
	if len(errors) > most && problems > 0 {
		return "", false
	}
	for _, i := range errors[:min(len(errors), most)] {
		keep[i] = true
	}
	who := "the run itself"
	if ran.Several && !keepOthers(lines[:start], keep) {
		who = "the run itself and what the other commands printed"
	}
	if len(errors) > most && !keep[errors[most]] {
		return fmt.Sprintf(" (the %d lines before it are %s; %d of them look like errors or warnings, and the first %d are here)", start, who, len(errors), most), true
	}
	return fmt.Sprintf(" (the %d lines before it are %s)", start, who), true
}

// keepOthers marks the lines that are not a test that passed or failed: some
// other command may have printed them. It returns false when they are too many.
func keepOthers(lines []string, keep []bool) bool {
	size := 0
	other := func(i int) bool {
		l := lines[i]
		return !keep[i] && l != "" && !passRe.MatchString(l) && !progressRe.MatchString(l)
	}
	for i := range lines {
		if other(i) {
			size += len(lines[i]) + 1
		}
	}
	if size > 2000 {
		return false
	}
	for i := range lines {
		keep[i] = keep[i] || other(i)
	}
	return true
}
