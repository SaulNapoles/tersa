package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testSession(t *testing.T) *Session {
	t.Setenv("TERSA_HOME", t.TempDir())
	s := NewSession(t.TempDir())
	t.Cleanup(s.Close)
	return s
}

func TestRunExitCodeAndOrder(t *testing.T) {
	s := testSession(t)
	r := s.Run("echo out1; echo err1 >&2; echo out2; exit 7", "", 5*time.Second, true)
	if r.Exit != 7 {
		t.Fatalf("exit = %d", r.Exit)
	}
	if string(r.Output) != "out1\nerr1\nout2\n" {
		t.Fatalf("output order: %q", r.Output)
	}
	f := Format(r, 1000, false)
	if !strings.HasSuffix(f, "[exit 7]") {
		t.Fatalf("format: %q", f)
	}
}

func TestSessionKeepsCwdAndEnv(t *testing.T) {
	s := testSession(t)
	dir := t.TempDir()
	os.Mkdir(dir+"/sub", 0o755)
	s.Run("cd '"+filepath.ToSlash(dir)+"/sub' && export FOO=bar", "", 5*time.Second, true)
	r := s.Run("pwd; echo $FOO", "", 5*time.Second, true)
	if !strings.Contains(string(r.Output), "/sub\nbar") {
		t.Fatalf("state not kept: %q", r.Output)
	}
	// non-persistent (parallel batch) runs see the state but don't change it
	s.Run("cd / && export FOO=changed", "", 5*time.Second, false)
	r = s.Run("pwd; echo $FOO", "", 5*time.Second, true)
	if !strings.Contains(string(r.Output), "/sub\nbar") {
		t.Fatalf("non-persistent run leaked state: %q", r.Output)
	}
}

func TestTimeoutKillsProcessGroup(t *testing.T) {
	s := testSession(t)
	start := time.Now()
	r := s.Run("sleep 30 & sleep 30; echo never", "", 500*time.Millisecond, true)
	if !r.TimedOut || r.Exit != 124 {
		t.Fatalf("timedout=%v exit=%d", r.TimedOut, r.Exit)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	if !strings.Contains(Format(r, 500, false), "timed out") {
		t.Fatal("format should say it timed out")
	}
}

func TestBackgroundChildDoesNotHang(t *testing.T) {
	s := testSession(t)
	start := time.Now()
	r := s.Run("(sleep 20; echo late) & echo now", "", 30*time.Second, true)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("waited %v for a background child holding the pipe", d)
	}
	if !strings.Contains(string(r.Output), "now") || r.Exit != 0 {
		t.Fatalf("got %q exit %d", r.Output, r.Exit)
	}
}

func TestStdinIsClosed(t *testing.T) {
	s := testSession(t)
	start := time.Now()
	r := s.Run("read x; echo got:$x", "", 5*time.Second, true)
	if time.Since(start) > 2*time.Second || !strings.Contains(string(r.Output), "got:") {
		t.Fatalf("command waiting on stdin: %q", r.Output)
	}
}

func TestBadCwd(t *testing.T) {
	s := testSession(t)
	r := s.Run("echo hi", "/no/such/dir", 5*time.Second, true)
	if r.Exit != 2 || !strings.Contains(string(r.Output), "directory not found") {
		t.Fatalf("got %q exit %d", r.Output, r.Exit)
	}
}

func TestBatchParallelIsFasterAndOrdered(t *testing.T) {
	s := testSession(t)
	start := time.Now()
	out := s.RunBatch([]string{"sleep 1; echo A", "sleep 1; echo B", "sleep 1; echo C; exit 1"}, "", 10*time.Second, true, 4000)
	if d := time.Since(start); d > 2500*time.Millisecond {
		t.Fatalf("parallel batch took %v", d)
	}
	ia, ib, ic := strings.Index(out, "A\n"), strings.Index(out, "B\n"), strings.Index(out, "C\n")
	if !(ia >= 0 && ia < ib && ib < ic) {
		t.Fatalf("order wrong:\n%s", out)
	}
	if !strings.HasPrefix(out, "3 commands · 2 exited 0") || !strings.Contains(out, "[exit 1") {
		t.Fatalf("summary wrong:\n%s", out)
	}
}

func TestBatchSequentialKeepsCd(t *testing.T) {
	s := testSession(t)
	dir := t.TempDir()
	out := s.RunBatch([]string{"cd " + dir, "pwd"}, "", 5*time.Second, false, 4000)
	if !strings.Contains(out, dir) {
		t.Fatalf("sequential batch lost cd:\n%s", out)
	}
}

func TestLargeOutputSavedAndShown(t *testing.T) {
	s := testSession(t)
	r := s.Run(`for i in $(seq 1 5000); do echo "line $i value=$((i*7))"; done; echo "ERROR: disk full at step 4321"`, "", 10*time.Second, true)
	f := Format(r, 1500, false)
	if len(f) > 1700 || !strings.Contains(f, "ERROR: disk full") {
		t.Fatalf("len %d\n%s", len(f), f)
	}
	i := strings.Index(f, "show id=")
	if i < 0 {
		t.Fatalf("no id in %s", f)
	}
	id := f[i+8 : i+16]
	got, err := Show(ShowOptions{ID: id, Lines: "2500-2502"})
	if err != nil || !strings.Contains(got, "2500: line 2500 value=17500") || !strings.Contains(got, "2502: line 2502") {
		t.Fatalf("show: %v\n%s", err, got)
	}
	got, _ = Show(ShowOptions{ID: id, Grep: "value=7000$", Context: 0})
	if !strings.Contains(got, "1000: line 1000 value=7000") {
		t.Fatalf("grep: %s", got)
	}
	if _, err := Show(ShowOptions{ID: "../../etc"}); err == nil {
		t.Fatal("bad id must be rejected")
	}
}
