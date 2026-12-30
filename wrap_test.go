package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// capture runs f with os.Stdout going to a pipe.
func capture(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	f()
	w.Close()
	os.Stdout = old
	return <-done
}

func TestWrapCommand(t *testing.T) {
	if runtime.GOOS == "windows" && detectShell().kind == "powershell" {
		t.Skip("needs bash")
	}
	t.Setenv("TERSA_HOME", t.TempDir())
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	mk := "all:\n\t@i=0; while [ $$i -lt 1500 ]; do echo \"compiling file number $$i of the project\"; i=$$((i+1)); done\n\t@echo 'src/a.go:3: error: needle'\n\t@exit 3\n"
	if err := os.WriteFile("Makefile", []byte(mk), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasCommand("make") {
		t.Skip("needs make")
	}
	code := 0
	out := capture(t, func() { code = wrapCommand([]string{"make"}) })
	if code != 2 { // make's own code for a failed target
		t.Errorf("exit code %d", code)
	}
	if !strings.Contains(out, "needle") || !strings.Contains(out, "omitted lines") || !strings.Contains(out, "to count or filter: `--all | …`]") || len(out) > 4500 {
		t.Errorf("len %d:\n%s", len(out), out)
	}
	// short output comes out exactly as it was
	if out := capture(t, func() { code = wrapCommand([]string{"ls", "Makefile"}) }); out != "Makefile\n" || code != 0 {
		t.Errorf("%q %d", out, code)
	}
	for _, args := range [][]string{{"touch", "evil"}, {"bash", "-c", "ls; touch evil"}, {"sh", "-c", "ls > evil"}, {"npm test"}, {"find", ".", "-fprint", "evil"}} {
		if out := capture(t, func() { code = wrapCommand(args) }); code != 126 || out != "" {
			t.Errorf("must refuse %s: %q %d", args, out, code)
		}
	}
	if capture(t, func() { code = wrapCommand([]string{"./gradlew", "build"}) }); code != 127 {
		t.Errorf("not there: %d", code)
	}
	if fileExists("evil") {
		t.Error("it ran a command that is not in the list")
	}
}

// An output that is too long to keep goes on to the agent, whole and in order.
func TestOutputTooLongToKeep(t *testing.T) {
	var got bytes.Buffer
	b := &limitedBuffer{over: &got}
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	const n = captureLimit>>20 + 3
	for i := 0; i < n; i++ {
		chunk[0] = byte(i)
		if k, err := b.Write(chunk); k != len(chunk) || err != nil {
			t.Fatal(k, err)
		}
		if i < captureLimit>>20 && got.Len() > 0 {
			t.Fatal("printed before it had to")
		}
	}
	if got.Len() != n<<20 || b.extra != 3<<20 || b.buf.Len() > 0 {
		t.Fatalf("%d bytes, %d extra, %d kept", got.Len(), b.extra, b.buf.Len())
	}
	for i := 0; i < n; i++ {
		if got.Bytes()[i<<20] != byte(i) {
			t.Fatalf("piece %d is out of order", i)
		}
	}
}

// With | tail -40 only a report is better than the end of the output.
func TestWrapForTail(t *testing.T) {
	if runtime.GOOS == "windows" || !hasCommand("make") {
		t.Skip("needs make and sh")
	}
	t.Setenv("TERSA_HOME", t.TempDir())
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	var tests, plain strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&tests, "=== RUN   Test%d\n--- PASS: Test%d (0.00s)\n", i, i)
		if i == 50 {
			tests.WriteString("=== RUN   TestNeedle\n    a_test.go:7: got 2, want 3\n--- FAIL: TestNeedle (0.00s)\n")
		}
		fmt.Fprintf(&plain, "line %d of a text that is no report of any kind\n", i)
	}
	tests.WriteString("FAIL\nFAIL\texample.com/a\t0.1s\nFAIL\n")
	files := map[string]string{"tests.txt": tests.String(), "plain.txt": plain.String(),
		"Makefile": "tests:\n\t@cat tests.txt\n\t@exit 1\nplain:\n\t@cat plain.txt\nerrors:\n\t@echo printed; echo problem >&2\n"}
	for name, text := range files {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	code := 0
	out := capture(t, func() { code = wrapCommand([]string{"--tail=40", "make", "tests"}) })
	if code != 2 || !strings.Contains(out, "a_test.go:7: got 2, want 3") || !strings.Contains(out, "TestNeedle") || strings.Count(out, "\n") > 15 {
		t.Errorf("%d: %s", code, out)
	}
	for _, option := range []string{"--tail=40", "--head=40"} {
		if out := capture(t, func() { code = wrapCommand([]string{option, "make", "plain"}) }); out != plain.String() || code != 0 {
			t.Errorf("%s: a text without a report has to stay as it is: %d characters", option, len(out))
		}
	}
	if capture(t, func() { code = wrapCommand([]string{"--tail=40", "touch", "evil"}) }); code != 126 || fileExists("evil") {
		t.Error("it ran a command that is not in the list")
	}
	// without 2>&1 the errors go straight to the agent; with it, to tail
	oldErr := os.Stderr
	defer func() { os.Stderr = oldErr }()
	r, w, _ := os.Pipe()
	os.Stderr = w
	out = capture(t, func() { wrapCommand([]string{"--tail=40", "make", "errors"}) })
	w.Close()
	if errs, _ := io.ReadAll(r); out != "printed\n" || string(errs) != "problem\n" {
		t.Errorf("%q %q", out, errs)
	}
	if out = capture(t, func() { os.Stderr = os.Stdout; wrapCommand([]string{"--tail=40", "make", "errors"}) }); out != "printed\nproblem\n" {
		t.Errorf("%q", out)
	}
	for _, c := range [][2]string{{someLines("a\nb\nc\n", 2, true), "b\nc"}, {someLines("a\nb\nc\n", 2, false), "a\nb\n"}, {someLines("a\nb", 5, true), "a\nb"}} {
		if c[0] != c[1] {
			t.Errorf("%q, want %q", c[0], c[1])
		}
	}
}

// Gemini CLI stops a command that prints nothing new for five minutes: tersa
// says that the program is still printing, with a dot that it erases.
func TestKeepAlive(t *testing.T) {
	old := beatEvery
	beatEvery = 30 * time.Millisecond
	defer func() { beatEvery = old }()
	run := func(prints bool) string {
		return capture(t, func() {
			out := &limitedBuffer{}
			stop := keepAlive(out)
			for i := 0; i < 5; i++ {
				if prints {
					_, _ = out.Write([]byte("one more line\n"))
				}
				time.Sleep(40 * time.Millisecond)
			}
			stop()
		})
	}
	t.Setenv("GEMINI_CLI", "")
	if s := run(true); s != "" {
		t.Errorf("other agents don't need it: %q", s)
	}
	t.Setenv("GEMINI_CLI", "1")
	if s := run(true); !strings.HasPrefix(s, ".\b \b") || strings.Join(clean([]byte(s)), "") != "" {
		t.Errorf("%q", s)
	}
	if s := run(false); s != "" { // stuck: Gemini must be able to notice
		t.Errorf("nothing printed: %q", s)
	}
}

// On Windows a pipe looks like NUL to os.SameFile: every output seemed lost.
func TestIsNull(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	file, err := os.Create(filepath.Join(t.TempDir(), "x"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if !isNull(null) || isNull(w) || isNull(file) {
		t.Errorf("null %v, pipe %v, file %v", isNull(null), isNull(w), isNull(file))
	}
}

func TestJoinArgs(t *testing.T) {
	for want, args := range map[string][]string{
		"npm test":                      {"npm", "test"},
		"grep 'a  b' 'it'\\''s' '' '*'": {"grep", "a  b", "it's", "", "*"},
		"echo '$HOME' 'a;b' '~' '!x'":   {"echo", "$HOME", "a;b", "~", "!x"},
		`go test ./... -run=TestA`:      {"go", "test", "./...", "-run=TestA"},
	} {
		if got := joinArgs(args); got != want {
			t.Errorf("%q: got %s", args, got)
		}
	}
}

// tersa-wrap can be a hard link: its notes must name the program that can show
// the saved output.
func TestSelfCommandOfTheWrapper(t *testing.T) {
	dir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	built := filepath.Join(dir, "tersa"+ext)
	if out, err := exec.Command("go", "build", "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	link := filepath.Join(dir, wrapName+ext)
	if err := os.Link(built, link); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	test := "package x\n\nimport (\n\t\"testing\"\n)\n\nfunc TestX(t *testing.T) {\n\tfor i := 0; i < 3000; i++ {\n\t\tt.Log(\"the step\", i*7919%1000, \"of the work is done\")\n\t}\n\tt.Fatal(\"needle\")\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "x_test.go"), []byte(test), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(link, "go", "test", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TERSA_HOME="+t.TempDir())
	out, _ := cmd.CombinedOutput()
	if s := string(out); !strings.Contains(s, "needle") || !strings.Contains(s, " show ") || strings.Contains(s, wrapName+ext+" show") || strings.Contains(s, wrapName+ext+"' show") {
		t.Errorf("%.300s … %s", s, s[max(0, len(s)-400):])
	}
}
