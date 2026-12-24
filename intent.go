package main

import (
	"regexp"
	"strings"
)

// Intent says what a command's output is for. Compacting only pays off when
// Claude doesn't need the omitted part: if it does, it asks again, and the
// extra turn costs more than the characters saved.
type Intent int

const (
	intentNoise   Intent = iota // builds, tests, installs, logs, listings: compact
	intentSearch                // grep/rg: every match was asked for, use a larger budget
	intentContent               // cat, sed -n, git diff: exact text was asked for, don't cut
)

const (
	searchBudget  = 16000 // a search that lost a match is run again, which costs more
	contentBudget = 30000 // what Bash itself shows
)

var (
	segmentRe = regexp.MustCompile(`&&|\|\||[;\n]`)
	logFileRe = regexp.MustCompile(`(?i)(\.(log|out|err)(\.\d+)?|/dev/null)$`)
	inlineRe  = regexp.MustCompile(`^(python[\d.]*|node|ruby|perl|deno|bun|php)$`)
	statRe    = regexp.MustCompile(`\s--(stat|shortstat|numstat|name-only|name-status)\b`)
)

// commandIntent classifies a command line by its text. It is a heuristic, not
// a shell parser: when parts disagree, the most careful reading wins.
func commandIntent(cmd string) Intent {
	best := intentNoise
	for _, seg := range segmentRe.Split(cmd, -1) {
		var in Intent
		for i, stage := range strings.Split(seg, "|") {
			// what comes out is what the last stage lets through; stages like
			// cut or sort only change the shape of what they get
			if i == 0 || !isReshaper(stage) {
				in = stageIntent(stage, i > 0)
			}
		}
		if in > best {
			best = in
		}
	}
	return best
}

// isReshaper: a filter that keeps the purpose of its input, as in
// `sed -n 1,80p main.go | cut -c1-200`.
func isReshaper(stage string) bool {
	w := strings.Fields(stage)
	return len(w) > 0 && contains([]string{"cut", "sort", "uniq", "tr", "column", "fold", "nl", "cat", "expand", "rev", "tee", "col"}, w[0])
}

// skipWords can come before the command itself.
var skipWords = []string{"sudo", "command", "rtk", "do", "then", "else", "time", "env", "nohup", "!", "{", "("}

// programOf returns the name of the program that a command runs, and its arguments.
func programOf(s string) (name string, args []string) {
	w := strings.Fields(s)
	for len(w) > 0 && (assignRe.MatchString(w[0]) || contains(skipWords, w[0])) {
		w = w[1:]
	}
	if len(w) == 0 {
		return "", nil
	}
	return w[0][strings.LastIndexByte(w[0], '/')+1:], w[1:]
}

// searches says if the output is what a program found in files, and nothing
// else: not `make | grep error`, where the lines are from make.
func searches(cmd string) bool {
	found := false
	for _, seg := range segmentRe.Split(cmd, -1) {
		first, _, _ := strings.Cut(seg, "|")
		switch name, args := programOf(first); name {
		case "", "cd", "export":
		case "grep", "egrep", "fgrep", "rg", "ag", "ack", "Select-String":
			found = true
		case "git":
			for len(args) > 1 && (args[0] == "-C" || args[0] == "-c") {
				args = args[2:]
			}
			if len(args) == 0 || args[0] != "grep" {
				return false
			}
			found = true
		default:
			return false
		}
	}
	return found
}

// stageIntent looks at one command of a pipeline. filter means that it reads
// another command's output, as in `npm test | tail -50`.
func stageIntent(s string, filter bool) Intent {
	name, args := programOf(s)
	if name == "" {
		return intentNoise
	}
	if inlineRe.MatchString(name) && len(args) > 0 && (contains([]string{"-c", "-e", "-p", "-"}, args[0]) || strings.Contains(s, "<<")) {
		return intentSearch // a script written for this question prints its answer
	}
	if contains(args, "--help") {
		return intentSearch
	}
	switch name {
	case "head", "tail":
		if filter {
			return intentContent // Claude already chose how much it wants
		}
		return fileIntent(args)
	case "cat", "bat", "nl", "sed", "awk", "read", "less", "more", "Get-Content", "gc", "type":
		return fileIntent(args)
	case "diff", "colordiff":
		return intentContent
	case "jq", "yq":
		if len(args) == 0 || strings.Trim(args[0], `'"`) == "." {
			return intentNoise // the whole document
		}
		return intentSearch
	case "gh":
		if contains(args, "diff") {
			return intentContent
		}
		if contains(args, "view") || contains(args, "api") {
			return intentSearch
		}
	case "grep", "egrep", "fgrep", "rg", "ag", "ack", "Select-String":
		return intentSearch
	case "git":
		for i := 0; i < len(args); i++ {
			switch a := args[i]; {
			case a == "-C" || a == "-c":
				i++
			case strings.HasPrefix(a, "-"):
			case a == "grep":
				return intentSearch
			case a == "diff" || a == "show" || a == "blame":
				if statRe.MatchString(s) {
					return intentNoise
				}
				return intentContent
			default:
				return intentNoise
			}
		}
	}
	return intentNoise
}

// fileIntent: reading files is content, unless all of them are logs.
func fileIntent(args []string) Intent {
	files, logs := 0, 0
	for _, a := range args {
		if strings.HasPrefix(a, "-") || !strings.ContainsAny(a, "./") {
			continue
		}
		files++
		if logFileRe.MatchString(strings.Trim(a, `"'`)) {
			logs++
		}
	}
	if files > 0 && files == logs {
		return intentNoise
	}
	return intentContent
}

// intentBudget is the default output budget for a command run through MCP.
func intentBudget(cmd string, def int) int {
	switch commandIntent(cmd) {
	case intentContent:
		return max(def, contentBudget)
	case intentSearch:
		return max(def, searchBudget)
	}
	return def
}
