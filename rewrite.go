package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Some agents can't replace a command's output after it runs, but let a hook
// change the command before. For those, `cd web && npm test` becomes
// `cd web && tersa-wrap npm test`. The agent's own shell still reads the line,
// so quotes, variables, globs, folders and exit codes work as always, in any
// shell; only the printed text is shorter. commands.go says for which programs.

// rewriteOpts says how to change a command line for an agent.
type rewriteOpts struct {
	goos string
	// after: another hook shortens the commands that end well (Claude Code).
	// Then only lines with tests, builds and the like are worth changing, for
	// when they fail, and only if nothing else in them needs that other hook.
	after bool
	// noLists: the agent runs listings without asking, and would ask for tersa.
	noLists bool
	// skip vetoes a program: the agent's shell has a function with its name, or
	// a permission rule mentions it.
	skip func(program string) bool
}

// rewriteCommand returns the line an agent should run instead, or ok=false to
// leave it alone.
func rewriteCommand(line string, o rewriteOpts) (string, bool) {
	self := wrapperCommand()
	if optedOut(line) || os.Getenv("TERSA_WRAP") == "never" || o.goos == "windows" && strings.Contains(self, "'") {
		return "", false
	}
	cmds, ok := splitCommand(line, o.goos == "windows")
	if !ok {
		return "", false
	}
	var b strings.Builder
	last, wrapped, worth := 0, false, !o.after
	for n, c := range cmds {
		if c.filter && linesRead(c) != "" && !cmds[n-1].filter {
			continue // | tail -40 only chooses how much the agent reads
		}
		away, lines := c.away || c.pipe || c.filter, ""
		if c.pipe && !c.away && !c.filter && n+1 < len(cmds) && (c.merged || o.goos != "windows") {
			lines = linesRead(cmds[n+1])
			away = lines == ""
		}
		i := programAt(c.words)
		k := unknown
		if i < len(c.words) && !c.unsure(i+1) {
			k = kindOf(c.words[i:])
			if o.goos == "windows" && !batchSafe(c.words[i:]) || o.goos != "windows" && strings.Contains(c.words[i], `\`) {
				k = unknown
			}
		}
		if o.after && (away || k == unknown && !isSetup(c.words) && !isQuiet(c.words)) {
			return "", false
		}
		if k == unknown || away || k == lists && (o.noLists || lines != "") {
			continue
		}
		if name := c.words[i]; o.skip != nil && !strings.ContainsAny(name, `/\`) && o.skip(name) {
			if o.after && k == works {
				return "", false
			}
			continue
		}
		b.WriteString(line[last:c.at[i]] + self + " " + lines)
		last, wrapped, worth = c.at[i], true, worth || k == works
	}
	return b.String() + line[last:], wrapped && worth
}

var countRe = regexp.MustCompile(`^(tail|head) (?:-n ?|--lines[= ]|-)(\d{2,6})$`)

// linesRead returns the option of tersa-wrap for a command whose output goes
// to c, when c is tail -40, head -n 40 or the like and nothing else. With fewer
// than ten lines, the one that tersa adds would hide too much.
func linesRead(c command) string {
	m := countRe.FindStringSubmatch(strings.Join(c.words, " "))
	if m == nil || c.away || c.pipe || c.unsure(0) {
		return ""
	}
	return "--" + m[1] + "=" + m[2] + " "
}

// batchSafe: npm and many others are .cmd files on Windows, and those read
// these characters again even inside quotes.
func batchSafe(words []string) bool {
	return !strings.ContainsAny(strings.Join(words, ""), "\"%!^&|<>\n")
}

// command is one simple command of a line.
type command struct {
	words  []string // as the program gets them; a $VARIABLE stays as it is written
	at     []int    // where each word starts in the line
	open   []bool   // the word has a $VARIABLE or a $(command)
	away   bool     // its output goes to a file, or it runs in the background
	pipe   bool     // its output goes to the next command
	filter bool     // it reads the output of the command before it
	merged bool     // its errors go with its output: 2>&1
}

// unsure: a word from i on could turn into an option or a subcommand that
// tersa wrap refuses, such as $ARGS. -j$(nproc) and "$DIR/tests" can't.
func (c command) unsure(i int) bool {
	for ; i < len(c.words); i++ {
		if c.open[i] && !harmlessRe.MatchString(pathVarRe.ReplaceAllString(c.words[i], "/")) {
			return true
		}
	}
	return false
}

var (
	harmlessRe = regexp.MustCompile(`(?s)^(--?[A-Za-z][^$]*|[^$]*/[^$]*)\$|(\)|\}|\$\w+)/[^$]*$`)

	// words that open or close a block: what is inside may print somewhere else
	blockRe = regexp.MustCompile(`^(if|then|else|elif|fi|for|foreach|while|until|do|done|case|esac|select|function|coproc|repeat|begin|end|switch|\[\[)$`)

	escapeRe  = regexp.MustCompile("(?s)\\\\([\"\\\\$`\n])") // an escaped character inside double quotes
	escapedRe = regexp.MustCompile(`(?s)\\.`)
	pathVarRe = regexp.MustCompile(`\$(HOME|PWD)\b|\$\{(HOME|PWD)\}`)
	varRe     = regexp.MustCompile(`\$[\w({@*#?$!-]`)
)

// expands: the text has a variable or a command whose value is not known here.
func expands(s string) bool {
	return varRe.MatchString(pathVarRe.ReplaceAllString(escapedRe.ReplaceAllString(s, ""), ""))
}

// splitCommand cuts a line into simple commands. ok is false when it has
// something that only a real shell can follow, such as groups, loops,
// functions and here-documents.
func splitCommand(line string, windows bool) (cmds []command, ok bool) {
	var (
		cur   command
		word  strings.Builder
		start = -1 // where the current word starts
		plain = "" // the word as it is written, or "'" when a part of it is quoted
		open  = false
		redir *redirect
		bad   = false
	)
	endWord := func() {
		if start < 0 {
			return
		}
		w := word.String()
		switch {
		case redir != nil:
			cur.away = cur.away || redir.takesOutput(w)
			cur.merged = cur.merged || redir.dup && redir.fd == "2" && w == "1"
			redir = nil
		case plain == "{" || plain == "}" || len(cur.words) == 0 && blockRe.MatchString(plain):
			bad = true
		default:
			cur.words, cur.at, cur.open = append(cur.words, w), append(cur.at, start), append(cur.open, open)
		}
		word.Reset()
		start, plain, open = -1, "", false
	}
	endCommand := func() {
		endWord()
		if redir != nil {
			bad = true // a redirection to nowhere
		}
		if len(cur.words) > 0 {
			cmds = append(cmds, cur)
			cur = command{}
		}
	}
	put := func(i int, s string, quoted bool) {
		if start < 0 {
			start = i
		}
		word.WriteString(s)
		if quoted {
			plain = "'"
		} else if plain != "'" {
			plain += s
		}
	}
	peek := func(i int) byte {
		if i < len(line) {
			return line[i]
		}
		return 0
	}
	for i := 0; i < len(line) && !bad; i++ {
		switch c := line[i]; c {
		case ' ', '\t':
			endWord()
		case '\n':
			endCommand()
		case ';':
			if peek(i+1) == ';' {
				return nil, false
			}
			endCommand()
		case '#':
			if start >= 0 {
				put(i, "#", false)
				continue
			}
			for i+1 < len(line) && line[i+1] != '\n' {
				i++
			}
		case '\\':
			next := peek(i + 1)
			switch {
			case next == 0 || next == '\r' || windows && (next == '"' || next == '\''):
				return nil, false
			case windows:
				put(i, `\`, false)
			case next == '\n': // the line goes on
				i++
			default:
				put(i, string(next), true)
				i++
			}
		case '\'':
			j := strings.IndexByte(line[i+1:], '\'')
			if j < 0 {
				return nil, false
			}
			put(i, line[i+1:i+1+j], true)
			i += j + 1
		case '"':
			j := closingQuote(line, i)
			if j < 0 {
				return nil, false
			}
			put(i, escapeRe.ReplaceAllString(line[i+1:j], "$1"), true)
			open = open || expands(line[i+1:j])
			i = j
		case '$':
			j := i
			switch next := peek(i + 1); {
			case next == '(':
				j = closing(line, i+1)
			case next == '{':
				if j = strings.IndexByte(line[i:], '}'); j > 0 {
					j += i
				}
			case next == '\'' || next == '"':
				j = -1
			case strings.IndexByte("@*#?$!-", next) >= 0:
				j++
			default:
				for isNameByte(peek(j + 1)) {
					j++
				}
			}
			if j < 0 {
				return nil, false
			}
			put(i, line[i:j+1], true)
			open = open || expands(line[i:j+1])
			i = j
		case '`', '(', ')', '\r':
			return nil, false
		case '|':
			if peek(i+1) == '|' {
				endCommand()
				i++
				continue
			}
			endWord()
			if peek(i+1) == '&' {
				i++
				cur.merged = true
			}
			cur.pipe = true
			endCommand()
			cur.filter = true
		case '&':
			switch peek(i + 1) {
			case '&':
				endCommand()
				i++
			case '>':
				endWord()
				if i++; peek(i+1) == '>' {
					i++
				}
				redir = &redirect{fd: "&"}
			default:
				endWord()
				cur.away = true
				endCommand()
			}
		case '<', '>':
			fd := ""
			if start >= 0 && isDigits(plain) {
				fd = plain
				word.Reset()
				start, plain = -1, ""
			}
			endWord()
			next := peek(i + 1)
			if redir != nil || next == '(' || c == '<' && next == '<' {
				return nil, false
			}
			if c == '>' && (next == '>' || next == '|') {
				i++
				next = peek(i + 1)
			}
			redir = &redirect{fd: fd, in: c == '<', dup: next == '&'}
			if redir.dup {
				i++
			}
		default:
			put(i, line[i:i+1], false)
		}
	}
	endCommand()
	return cmds, !bad && len(cmds) > 0
}

type redirect struct {
	fd      string // "", a number, or "&" for both
	in, dup bool   // <, >&
}

// takesOutput: with this redirection the agent has nothing to read, or reads
// the command's output later from a file.
func (r redirect) takesOutput(target string) bool {
	switch {
	case r.dup:
		return !isDigits(target)
	case target == "/dev/null" || target == "$null":
		return r.fd != "2" && !r.in
	}
	return true
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// closing returns where the parenthesis that opens at i ends, or -1.
func closing(line string, i int) int {
	for depth := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '\'':
			j := strings.IndexByte(line[i+1:], '\'')
			if j < 0 {
				return -1
			}
			i += j + 1
		case '"':
			if i = closingQuote(line, i); i < 0 {
				return -1
			}
		case '#', '`': // a comment could hide the end
			return -1
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// closingQuote returns where the double quote that opens at i ends, or -1.
func closingQuote(line string, i int) int {
	for i++; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '"':
			return i
		case '`':
			return -1
		case '$':
			if i+1 < len(line) && line[i+1] == '(' {
				if i = closing(line, i+1); i < 0 {
					return -1
				}
			}
		}
	}
	return -1
}

// shellNames tells which programs are functions or aliases in the agent's
// shell, such as a lazy nvm or the grep that Claude Code brings: tersa would
// run something else or nothing. Agents save them in a folder of snapshots;
// without one, it looks in the user's own files, and wants the program to be
// in the PATH.
func shellNames(snapshots string) func(program string) bool {
	var text strings.Builder
	files, _ := filepath.Glob(filepath.Join(snapshots, "*"))
	fromAgent := snapshots != "" && len(files) > 0
	if !fromAgent {
		files = nil
		for _, f := range []string{".zshenv", ".zprofile", ".zshrc", ".bash_profile", ".bashrc", ".bash_aliases", ".profile"} {
			files = append(files, homePath(f))
		}
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		text.Write(data)
		text.WriteByte('\n')
	}
	return func(program string) bool {
		return definesName(text.String(), program) || !fromAgent && !hasCommand(program)
	}
}

// definesName looks for a function or an alias in the text of shell files.
func definesName(text, name string) bool {
	n := regexp.QuoteMeta(name)
	if regexp.MustCompile(`(?m)^\s*(eval \$')?(function\s+)?` + n + `\s*\(\s*\)|^\s*(eval \$')?function\s+` + n + `(\s|\{|$)`).MatchString(text) {
		return true
	}
	subs, isList := listTools[name]
	for _, m := range regexp.MustCompile(`(?m)^\s*alias\s+(?:-\S+\s+)*`+n+`=(.*)$`).FindAllStringSubmatch(text, -1) {
		// ls='ls -G' only adds colors; make='make -j8' matters
		w := strings.Fields(strings.Trim(m[1], ` '"$`))
		if !isList || subs != "" || len(w) == 0 || strings.Trim(w[0], `'"\`) != name {
			return true
		}
	}
	return false
}
