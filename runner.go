package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const captureLimit = 32 << 20 // keep at most 32 MB of output per command

// Session keeps the working directory and exported variables between calls,
// so `cd` and `export` behave like in a terminal.
type Session struct {
	mu    sync.Mutex
	cwd   string
	state string // path prefix for state files
	sh    shell  // shell override (tests); zero value means detectShell()
}

func NewSession(cwd string) *Session {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	dir := sessionsDir()
	_ = os.MkdirAll(dir, 0o700)
	return &Session{cwd: cwd, state: filepath.Join(dir, fmt.Sprintf("%d-%s", os.Getpid(), newID()))}
}

func (s *Session) Cwd() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cwd
}

func (s *Session) Reset(cwd string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cwd != "" {
		s.cwd = cwd
	}
	os.Remove(s.state + ".env")
}

func (s *Session) Close() {
	os.Remove(s.state + ".env")
	os.Remove(s.state + ".cwd")
}

// RunResult is the outcome of one command.
type RunResult struct {
	Command  string
	Dir      string // directory the command ran in
	Output   []byte
	Exit     int
	Duration time.Duration
	TimedOut bool
	Detached bool // background children kept the pipes open; we stopped waiting
	Err      string
}

type limitedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	extra int
	over  io.Writer // what doesn't fit goes here, after all the rest
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	room := captureLimit - l.buf.Len()
	if l.over != nil && (l.extra > 0 || len(p) > room) {
		if l.extra == 0 {
			_, _ = l.over.Write(l.buf.Bytes())
			l.buf.Reset()
		}
		l.extra += len(p)
		return l.over.Write(p)
	}
	if room <= 0 {
		l.extra += len(p)
		return len(p), nil
	}
	if len(p) > room {
		l.buf.Write(p[:room])
		l.extra += len(p) - room
		return len(p), nil
	}
	return l.buf.Write(p)
}

// Run executes cmd with bash. If persist is true, cd/export changes are kept
// for the next call; batch commands that run in parallel use persist=false.
func (s *Session) Run(cmd string, cwd string, timeout time.Duration, persist bool) RunResult {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	s.mu.Lock()
	dir := s.cwd
	s.mu.Unlock()
	if cwd != "" {
		if filepath.IsAbs(cwd) {
			dir = cwd
		} else {
			dir = filepath.Join(dir, cwd)
		}
	}
	statePrefix := s.state
	writePrefix := s.state
	if !persist {
		writePrefix = s.state + "-tmp-" + newID()
		defer os.Remove(writePrefix + ".env")
		defer os.Remove(writePrefix + ".cwd")
	}
	sh := s.sh
	if sh.path == "" {
		sh = detectShell()
	}
	var script string
	if sh.kind == "powershell" {
		// No bash available (Windows without Git for Windows): run with
		// PowerShell. The working directory is kept; variables are not.
		script = strings.Join([]string{
			`$ErrorActionPreference = 'Continue'`,
			`try { Set-Location -LiteralPath $env:TERSA_CWD -ErrorAction Stop } catch { [Console]::Error.WriteLine("tersa: directory not found: $env:TERSA_CWD"); exit 2 }`,
			`$global:LASTEXITCODE = 0`,
			cmd,
			`$__tersa_ok = $?; $__tersa_rc = $LASTEXITCODE; if (-not $__tersa_rc -and -not $__tersa_ok) { $__tersa_rc = 1 }`,
			`(Get-Location).ProviderPath | Out-File -Encoding utf8 -LiteralPath ($env:TERSA_W + '.cwd')`,
			`exit $__tersa_rc`,
		}, "\n")
	} else {
		script = strings.Join([]string{
			`__tersa_w=$TERSA_W; __tersa_r=$TERSA_R; __tersa_cwd=$TERSA_CWD`,
			`unset TERSA_W TERSA_R TERSA_CWD`,
			// pwd -W prints a Windows path under Git Bash; elsewhere it fails and we use pwd
			`trap '{ pwd -W 2>/dev/null || pwd; } > "$__tersa_w.cwd" 2>/dev/null; export -p > "$__tersa_w.env" 2>/dev/null' EXIT`,
			`[ -f "$__tersa_r.env" ] && . "$__tersa_r.env" >/dev/null 2>&1`,
			`cd "$__tersa_cwd" 2>/dev/null || { echo "tersa: directory not found: $__tersa_cwd" >&2; exit 2; }`,
			cmd,
		}, "\n")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, sh.path, append(sh.args, script)...)
	c.Env = append(os.Environ(),
		"TERSA_R="+statePrefix, "TERSA_W="+writePrefix, "TERSA_CWD="+dir,
		"PAGER=cat", "GIT_PAGER=cat", "TERM=dumb", "NO_COLOR=1", "CLICOLOR=0")
	out := &limitedBuffer{}
	c.Stdout, c.Stderr = out, out // one pipe keeps stdout/stderr in order
	setupProcess(c)               // own process group, killed as a whole on timeout
	// If the command exits but a background child still holds the pipe,
	// stop waiting after a moment instead of hanging.
	c.WaitDelay = 250 * time.Millisecond

	start := time.Now()
	err := c.Run()
	r := RunResult{Command: cmd, Dir: dir, Duration: time.Since(start)}
	r.Output = out.buf.Bytes()
	if out.extra > 0 {
		r.Output = append(r.Output, []byte(fmt.Sprintf("\n[tersa: %d more bytes discarded]", out.extra))...)
	}
	if ctx.Err() == context.DeadlineExceeded {
		r.TimedOut = true
		r.Exit = 124
	} else if errors.Is(err, exec.ErrWaitDelay) {
		r.Detached = true
		if c.ProcessState != nil {
			r.Exit = c.ProcessState.ExitCode()
		}
	} else if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
		r.Exit = ee.ExitCode()
	} else if err != nil {
		r.Exit = -1
		r.Err = err.Error()
	}
	if persist && !r.TimedOut {
		if b, err := os.ReadFile(writePrefix + ".cwd"); err == nil {
			if d := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")); d != "" {
				s.mu.Lock()
				s.cwd = d
				s.mu.Unlock()
			}
		}
	}
	return r
}

// Format turns a result into the compact text the agent sees.
func Format(r RunResult, maxChars int, withCmd bool) string {
	lines := clean(r.Output)
	var b strings.Builder
	if withCmd {
		fmt.Fprintf(&b, "$ %s\n", shortenLine(strings.TrimSpace(r.Command), 200))
	}
	id := ""
	d := Digest(r.Output, DigestOptions{MaxChars: maxChars, Search: searches(r.Command), Docs: readsDocs(r.Command),
		Ran: origin{Failed: r.Exit != 0 || r.TimedOut || r.Err != "", Several: severalPrograms(r.Command)}})
	if d.Truncated {
		id = saveOutput(fmt.Sprintf("$ %s (exit %d)", r.Command, r.Exit), lines)
	}
	if d.Text != "" {
		b.WriteString(d.Text)
		b.WriteByte('\n')
	}
	var meta []string
	meta = append(meta, fmt.Sprintf("exit %d", r.Exit))
	if r.Duration >= 500*time.Millisecond {
		meta = append(meta, fmt.Sprintf("%.1fs", r.Duration.Seconds()))
	}
	if d.Text == "" {
		meta = append(meta, "no output")
	}
	if r.TimedOut {
		meta = append(meta, "timed out, process killed")
	}
	if r.Detached {
		meta = append(meta, "background processes still running")
	}
	if r.Err != "" {
		meta = append(meta, r.Err)
	}
	switch {
	case d.Truncated && id == "":
		meta = append(meta, "what is omitted could not be saved")
	case d.Truncated:
		meta = append(meta, fmt.Sprintf("%d→%d chars · full output: show id=%s", d.OrigChars, d.OutChars, id))
	}
	fmt.Fprintf(&b, "[%s]", strings.Join(meta, " · "))
	logStat("compact", len(r.Output), b.Len(), r.Dir)
	return b.String()
}

// RunBatch runs several independent commands and returns one combined report.
// The character budget is shared: small outputs leave room for large ones.
func (s *Session) RunBatch(cmds []string, cwd string, timeout time.Duration, parallel bool, maxChars int) string {
	n := len(cmds)
	results := make([]RunResult, n)
	if parallel {
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for i, c := range cmds {
			wg.Add(1)
			go func(i int, c string) {
				defer wg.Done()
				sem <- struct{}{}
				results[i] = s.Run(c, cwd, timeout, false)
				<-sem
			}(i, c)
		}
		wg.Wait()
	} else {
		for i, c := range cmds {
			results[i] = s.Run(c, cwd, timeout, true)
		}
	}
	// share budget: give each its need if small, split the rest evenly
	need := make([]int, n)
	for i, r := range results {
		need[i] = len(Digest(r.Output, DigestOptions{}).Text) + 80
	}
	alloc := shareBudget(need, maxChars)
	parts := make([]string, n)
	ok := 0
	for i, r := range results {
		if r.Exit == 0 {
			ok++
		}
		parts[i] = fmt.Sprintf("── [%d] %s", i+1, Format(r, alloc[i], true))
	}
	return fmt.Sprintf("%d commands · %d exited 0\n%s", n, ok, strings.Join(parts, "\n"))
}

func shareBudget(need []int, total int) []int {
	n := len(need)
	alloc := make([]int, n)
	if n == 0 {
		return alloc
	}
	left := total
	open := make([]int, 0, n)
	for i := range need {
		open = append(open, i)
	}
	for len(open) > 0 {
		share := left / len(open)
		var next []int
		progressed := false
		for _, i := range open {
			if need[i] <= share {
				alloc[i] = need[i]
				left -= need[i]
				progressed = true
			} else {
				next = append(next, i)
			}
		}
		open = next
		if !progressed {
			for _, i := range open {
				alloc[i] = share
			}
			break
		}
	}
	for i := range alloc {
		if alloc[i] < 300 {
			alloc[i] = 300
		}
	}
	return alloc
}
