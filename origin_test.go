package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type part struct {
	cmd, out string
	facts    []string // what must not disappear without a word
}

func mixedParts() []part {
	const pytestStart = "============================= test session starts ==============================\ncollected 60 items\n\n"
	mochaRun := "\n  Cart\n" + many(80, "    ✔ does the thing number %d right")
	goLines := many(120, "2026/12/29 10:00:00 server: request %d handled for a client")
	jestRun := many(60, "PASS src/part%d.test.js") + many(60, "  ✓ does the thing number %d right (2 ms)")
	return []part{
		{"mypy .", many(40, "app/mod.py:%d: error: Incompatible types in assignment (expression has type \"str\")  [assignment]") + "Found 40 errors in 1 file (checked 90 source files)\n", []string{"Incompatible types in assignment", "app/mod.py", "39"}},
		{"npx tsc", many(3, "src/a.ts(%d,7): error TS2322: Type 'string' is not assignable to type 'number'."), []string{"src/a.ts", "TS2322"}},
		{"npx eslint .", "\n/x/src/pay.js\n" + many(12, "  %d:7  error  'total' is not defined  no-undef") + "\n✖ 12 problems (12 errors, 0 warnings)\n", []string{"src/pay.js", "'total' is not defined"}},
		{"git status", "On branch main\nChanges not staged for commit:\n\tmodified:   src/pay.js\n\n", []string{"src/pay.js", "On branch main"}},
		{"git status -s", many(300, " M src/some/folder/of/files/file%d.js"), []string{"file150.js"}},
		{"node report.js", many(400, "the customer number %d has a balance to look at"), []string{"customer number 200 "}},
		{"pytest", pytestStart + many(40, "tests/test_%d.py ....F [ 3%%]") + "\n=================================== FAILURES ===================================\n_________________________________ test_total __________________________________\n\n>       assert total() == 3\nE       assert 2 == 3\n\ntests/test_a.py:4: AssertionError\n=========================== short test summary info ============================\nFAILED tests/test_a.py::test_total - assert 2 == 3\n========================= 1 failed, 59 passed in 1.20s =========================\n", []string{"test_total", "assert 2 == 3", "1 failed, 59 passed"}},
		{"npx mocha", mochaRun + "    1) adds\n\n\n  80 passing (1s)\n  1 failing\n\n  1) Cart\n       adds:\n     AssertionError: expected 1 to equal 2\n      at Context.<anonymous> (test/cart.js:9:10)\n\n", []string{"expected 1 to equal 2", "1 failing"}},
		{"npx mocha --reporter spec", mochaRun + "\n\n  80 passing (1s)\n\n", []string{"80 passing"}},
		{"npx jest --coverage", jestRun + "Jest: \"global\" coverage threshold for branches (80%) not met: 71%\nTest Suites: 60 passed, 60 total\nTests:       60 passed, 60 total\nSnapshots:   0 total\nTime:        2 s\n", []string{"not met: 71%"}},
		{"go test ./...", goLines + "--- FAIL: TestTotal (0.00s)\n    total_test.go:9: got 2, want 3\nFAIL\nFAIL\texample.com/a\t0.012s\nok  \texample.com/b\t0.010s\nFAIL\n", []string{"total_test.go:9: got 2, want 3"}},
		{"go test -v ./...", strings.Repeat("=== RUN   TestFine\n--- PASS: TestFine (0.00s)\n", 90) + "=== RUN   TestSum\n    sum_test.go:7: got 5, want 6\n--- FAIL: TestSum (0.00s)\nFAIL\nFAIL\texample.com/c\t0.012s\nFAIL\n", []string{"sum_test.go:7: got 5, want 6"}},
		{"git log", fakeLog(40, ""), []string{"Subject number 25"}},
		{"npm ls", "app@1.0.0 /x\n" + many(200, "├── package-with-some-name-%d@1.0.0") + "└── zeta@9.9.9\n", nil},
	}
}

// what a text says when something is not in it
var admitsRe = regexp.MustCompile(`omitted\]|only numbers differ|more lines|shortened|the other commands printed|look like errors or warnings, and|… and \d+ more|not shown|others? (are|is) left out|other lines`)

// When the output has what two programs printed, a text that says "complete",
// "all" or "passed" must have what matters of both.
func TestPairsOfPrograms(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	short := 0
	for _, a := range mixedParts() {
		for _, b := range mixedParts() {
			if a.cmd == b.cmd {
				continue
			}
			for _, cmd := range []string{a.cmd + "; " + b.cmd, "make check"} {
				for _, stderr := range []bool{false, true} {
					r := result{cmd: cmd, stdout: a.out + b.out}
					if stderr {
						r.stdout, r.stderr = a.out, b.out
					}
					out, errs, ok := shrink(r)
					if !ok {
						continue
					}
					short++
					text := out + "\n" + errs
					for _, p := range []part{a, b} {
						for _, f := range p.facts {
							if strings.Contains(text, f) {
								continue
							}
							if !admitsRe.MatchString(text) {
								t.Errorf("%s (%s then %s, stderr %v): lost %q without a word:\n%.700s", cmd, a.cmd, b.cmd, stderr, f, text)
							}
						}
					}
				}
			}
		}
	}
	if short < 100 {
		t.Errorf("only %d outputs were shortened", short)
	}
}

func shorten(t *testing.T, r result) string {
	t.Helper()
	out, errs, ok := shrink(r)
	if !ok {
		return r.stdout + r.stderr
	}
	return out + "\n" + errs
}

// A run that ends with an error never "passed", whatever its totals say.
func TestFailedCommandDidNotPass(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	passed := many(200, "  ✓ does the thing number %d right (2 ms)") + "\nTest Suites: 60 passed, 60 total\nTests:       200 passed, 200 total\nSnapshots:   0 total\nTime:        2 s\n"
	if text := shorten(t, result{cmd: "npx jest", stdout: passed}); !strings.HasPrefix(text, "The tests passed") {
		t.Fatalf("not even when it passed: %.200s", text)
	}
	for name, text := range map[string]string{
		"shrink": shorten(t, result{cmd: "npx jest", stdout: passed, failed: true}),
		"run":    Format(RunResult{Command: "npx jest", Output: []byte(passed), Exit: 1}, 4000, true),
	} {
		if strings.Contains(text, "tests passed (") {
			t.Errorf("%s: %.300s", name, text)
		}
	}
	cwd := t.TempDir()
	for exit, want := range map[string]bool{"0": true, "1": false} {
		ev := map[string]any{"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "npx jest"}}, "result": "Command exited with code " + exit + ".\n\nCommand output:\n" + passed, "cwd": cwd}
		if got, _ := answer(t, "antigravity", ev)["overwriteResult"].(string); strings.Contains(got, "The tests passed") != want {
			t.Errorf("antigravity, exit code %s: %.300s", exit, got)
		}
		n := 0
		if exit == "1" {
			n = 1
		}
		if got := string(mustJSON(t, answer(t, "opencode", map[string]any{"command": "npx jest", "cwd": cwd, "output": passed, "exit": n}))); strings.Contains(got, "The tests passed") != want {
			t.Errorf("opencode, exit code %s: %.300s", exit, got)
		}
	}
	for tail, want := range map[string]bool{"Command exited with code 1.": true, "exit status 2": true, "exit code: -1": true, "Exited with code 0": false, "exit code 0": false} {
		if exitedRe.MatchString(tail) != want {
			t.Errorf("%q: %v", tail, !want)
		}
	}
	// Claude Code's hook doesn't get the exit code
	text := shorten(t, result{cmd: "npx jest --coverage || true", stdout: strings.Replace(passed, "\nTest Suites", "\nJest: \"global\" coverage threshold for branches (80%) not met: 71%\nTest Suites", 1)})
	if !strings.Contains(text, "not met: 71%") {
		t.Errorf("the coverage is missing: %.300s", text)
	}
}

func TestWhatComesAfterTheReport(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	var goRun string
	for _, p := range mixedParts() {
		if p.cmd == "go test ./..." {
			goRun = p.out
		}
	}
	if text := shorten(t, result{cmd: "make", stdout: goRun + "deploy: the bucket is full\n"}); !strings.Contains(text, "the bucket is full") || !strings.Contains(text, "got 2, want 3") {
		t.Errorf("after go test: %.600s", text)
	}
	// more errors before the report than there is room for
	pytest := many(30, "ERROR: the server %d did not start") + many(90, "tests/test_%d.py ....F [ 3%%]") + "\n=================================== FAILURES ===================================\n_________________________________ test_total __________________________________\n\nE       assert 2 == 3\n\ntests/test_a.py:4: AssertionError\n========================= 1 failed, 59 passed in 1.20s =========================\n"
	if text := shorten(t, result{cmd: "pytest", stdout: pytest}); !strings.Contains(text, "server 0 did not") || !strings.Contains(text, "30 of them look like errors") {
		t.Errorf("many errors: %.600s", text)
	}
}

func TestSeveralPrograms(t *testing.T) {
	for cmd, want := range map[string]bool{"npm test": false, "cd web && npm test": false, "npm test; echo $?": false, "mypy . && pytest": true, "make check": true, "bash ci.sh": true, "./ci.sh": true, "npm test --silent": true, "run-s lint unit": true} {
		if severalPrograms(cmd) != want {
			t.Errorf("%q: %v", cmd, !want)
		}
	}
}

// The marks in stderr have the numbers of the lines in the saved file.
func TestLinesOfStderr(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	words := strings.Fields("red green blue black white pink gray brown gold silver")
	var b strings.Builder
	for i := 0; i < 400; i++ {
		b.WriteString(strings.Repeat(words[i%10]+words[i/10%10]+words[i/100]+" ", 3) + "\n")
	}
	stdout := many(50, "line %d of the output")
	_, errs, ok := shrink(result{cmd: "node x.js", stdout: stdout, stderr: b.String()})
	m := regexp.MustCompile(`lines (\d+)-(\d+) omitted`).FindStringSubmatch(errs)
	if !ok || m == nil {
		t.Fatalf("no mark: %.500s", errs)
	}
	from, _ := strconv.Atoi(m[1])
	saved := strings.Split(strings.TrimSuffix(stdout, "\n")+"\n----- stderr -----\n"+b.String(), "\n")
	before, _, _ := strings.Cut(errs, "··· [lines")
	kept := strings.Split(strings.TrimRight(before, "\n "), "\n")
	if last := kept[len(kept)-1]; strings.TrimSpace(saved[from-2]) != last {
		t.Errorf("the mark starts at %d, after %q, but there the file has %q", from, last, saved[from-2])
	}
}

// npm says what the script runs: with a linter before the tests, what the
// linter said stays.
func TestScriptOfSeveralPrograms(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	said := "Code style issues found in the above file. Run Prettier with --write to fix."
	passed := many(200, "  ✓ does the thing number %d right (2 ms)") + "\nTests:       200 passed, 200 total\nTime:        2 s\n"
	for name, head := range map[string]string{
		"npm":     "\n> x@1.0.0 test\n> prettier --check .; jest\n\n",
		"pretest": "\n> x@1.0.0 pretest\n> prettier --check .\n\n" + said + "\n\n> x@1.0.0 test\n> jest\n\n",
		"yarn":    "yarn run v1.22.22\n$ prettier --check . || true; jest\n",
	} {
		if text := shorten(t, result{cmd: "npm test", stdout: head + said + "\n" + passed}); !strings.Contains(text, said) {
			t.Errorf("%s: what the linter said is gone:\n%s", name, text)
		}
	}
	if scriptOfSeveral(strings.Split("\n> x@1.0.0 test\n> mocha --reporter spec test/\n\n"+passed, "\n")) {
		t.Error("mocha alone is one program")
	}
}
