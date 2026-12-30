package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// wrapCommand runs a program for an agent and prints its output, shortened
// when it is long, with the program's exit code. rewrite.go puts it in front
// of commands. It refuses programs that a hook would not have wrapped: a
// permission rule that allows "tersa wrap" must not be a way to run anything.
//
// With --tail=40 or --head=40 its output goes to a program that keeps only
// those lines, so it is changed only for a report, which has what they lack.
func wrapCommand(args []string) int {
	var visible func(string) string
	if len(args) > 0 {
		if m := linesRe.FindStringSubmatch(args[0]); m != nil {
			n, _ := strconv.Atoi(m[2])
			visible = func(text string) string { return someLines(text, n, m[1] == "tail") }
			args = args[1:]
		}
	}
	if len(args) == 0 || kindOf(args) == unknown || runtime.GOOS == "windows" && !batchSafe(args) {
		os.Stderr.WriteString("tersa: this only runs known test, build, install and listing commands; add ` # tersa:raw` to the command to run it without tersa\n")
		return 126
	}
	path, err := exec.LookPath(args[0])
	if err != nil && !errors.Is(err, exec.ErrDot) {
		if fileExists(args[0]) {
			os.Stderr.WriteString("tersa: " + args[0] + ": permission denied\n")
			return 126
		}
		os.Stderr.WriteString("tersa: " + args[0] + ": command not found (if it is a function or an alias of your shell, add ` # tersa:raw` to the command)\n")
		return 127
	}
	if isNull(os.Stdout) { // nobody reads it: there is nothing to shorten
		return runWrapped(path, args, nil, os.Stderr)
	}
	out := &limitedBuffer{over: os.Stdout}
	errs := os.Stderr
	// with 2>/dev/null the agent doesn't want the errors, and without 2>&1 they
	// don't go to that other program
	if !isNull(errs) && (visible == nil || oneOutput()) {
		errs = nil // both go to one text, in the order they were printed
	}
	stopBeat := keepAlive(out)
	code := runWrapped(path, args, out, errs)
	stopBeat()
	out.mu.Lock()
	text, printed := out.buf.String(), out.extra > 0
	out.mu.Unlock()
	if printed {
		return code // it was too much to keep
	}
	cwd, _ := os.Getwd()
	line := joinArgs(args)
	safely(func() {
		shown := agentShows(text, code)
		if visible != nil {
			shown = agentShows(visible(text), 0) // the exit code is the one of tail
		}
		if short, _, ok := shrink(result{cmd: line, cwd: cwd, stdout: text, shown: shown, visible: visible, failed: code != 0}); ok {
			text = short + "\n"
		}
	})
	_, _ = os.Stdout.WriteString(text)
	return code
}

var linesRe = regexp.MustCompile(`^--(tail|head)=(\d+)$`)

// someLines returns the first n lines of a text, or the last ones.
func someLines(text string, n int, last bool) string {
	lines := strings.SplitAfter(strings.TrimSuffix(text, "\n"), "\n")
	switch {
	case len(lines) <= n:
	case last:
		lines = lines[len(lines)-n:]
	default:
		lines = lines[:n]
	}
	return strings.Join(lines, "")
}

// runWrapped runs the program and returns the exit code a shell would give.
// Without out, its output goes where tersa's does; without errs, its errors
// go to out.
func runWrapped(path string, args []string, out *limitedBuffer, errs *os.File) int {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(stop)
	command := func(path string, args []string) *exec.Cmd {
		c := &exec.Cmd{Path: path, Args: args, Stdin: os.Stdin, Stdout: os.Stdout, WaitDelay: time.Second} // a child left behind must not hang the agent
		if out != nil {
			c.Stdout = out
		}
		if c.Stderr = c.Stdout; errs != nil {
			c.Stderr = errs
		}
		return c
	}
	c := command(path, args)
	err := c.Start()
	if errors.Is(err, syscall.ENOEXEC) { // a script without #!: shells run it with sh
		c = command("/bin/sh", append([]string{"sh", path}, args[1:]...))
		err = c.Start()
	}
	if err != nil {
		os.Stderr.WriteString("tersa: " + err.Error() + "\n")
		return 126
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err = <-done:
	case s := <-stop: // the agent gave up waiting: show what there is
		if s == os.Interrupt { // Ctrl-C reaches the program too: twice could mean "right now"
			select {
			case <-done:
				return exitCode(s)
			case <-time.After(500 * time.Millisecond):
			}
		}
		_ = c.Process.Signal(s)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = c.Process.Kill()
		}
		return exitCode(s)
	}
	ee := (*exec.ExitError)(nil)
	switch {
	case !errors.As(err, &ee):
		if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			return 1
		}
		return 0
	case ee.ExitCode() >= 0:
		return ee.ExitCode()
	}
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && runtime.GOOS != "windows" {
		return exitCode(ws.Signal())
	}
	return 1
}

// exitCode is what shells return for a command that a signal ended.
func exitCode(s os.Signal) int {
	if n, ok := s.(syscall.Signal); ok {
		return 128 + int(n)
	}
	return 130
}

// oneOutput: the errors go where the output does. On Windows two pipes always
// look the same, so there rewrite.go wants to see 2>&1.
func oneOutput() bool {
	a, err1 := os.Stdout.Stat()
	b, err2 := os.Stderr.Stat()
	return err1 == nil && err2 == nil && os.SameFile(a, b)
}

var beatEvery = time.Minute

// keepAlive: Gemini CLI stops a command that shows nothing new for five
// minutes. While the program does print, a dot that is erased at once says so.
func keepAlive(out *limitedBuffer) (stop func()) {
	if os.Getenv("GEMINI_CLI") == "" {
		return func() {}
	}
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for seen := 0; ; {
			select {
			case <-quit:
				return
			case <-time.After(beatEvery):
			}
			out.mu.Lock()
			now := out.buf.Len() + out.extra
			out.mu.Unlock()
			if now == seen {
				continue // as quiet as it would be without tersa
			}
			seen = now
			_, _ = os.Stdout.WriteString(".")
			select {
			case <-quit:
			case <-time.After(300 * time.Millisecond): // long enough to be seen
			}
			_, _ = os.Stdout.WriteString("\b \b")
		}
	}()
	return func() { close(quit); <-ended }
}

// agentShows is how much of an output the agent would give to the model
// without tersa, for the statistics.
func agentShows(text string, code int) int {
	switch {
	case os.Getenv("CLAUDECODE") != "":
		return len(claudeCodeView(text, code))
	case os.Getenv("GEMINI_CLI") != "":
		return min(len(text), 40000)
	}
	return min(len(text), 10000) // Codex; Cursor doesn't say
}

// joinArgs writes words as a command line for sh.
func joinArgs(args []string) string {
	words := make([]string, len(args))
	for i, a := range args {
		if words[i] = a; a == "" || strings.ContainsAny(a, " \t\n'\"$`\\|&;<>()*?[]{}~#!") {
			words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(words, " ")
}
