package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func many(n int, format string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, format+"\n", i)
	}
	return b.String()
}

func TestReportOfFailedTests(t *testing.T) {
	noise := "a passing test printed this line about number %d and it is long enough"
	cases := map[string]struct {
		out        string
		want, gone []string
	}{
		"go": {
			"=== RUN   TestNoisy\n" + many(200, noise) + "--- PASS: TestNoisy (0.00s)\n" +
				many(12, "=== RUN   TestOk%d") + many(12, "--- PASS: TestOk%d (0.00s)") +
				"=== RUN   TestBad\n=== RUN   TestBad/one\n    a_test.go:9: got 2, want 3\n--- FAIL: TestBad (0.00s)\n    --- FAIL: TestBad/one (0.00s)\nFAIL\nFAIL\tx/y\t0.1s\nok  \tx/z\t0.2s\nFAIL\n",
			[]string{"got 2, want 3", "--- FAIL: TestBad/one", "FAIL\tx/y", "go test: 2 failed, 13 passed, packages: 2"}, []string{"passing test printed", "TestOk5", "omitted"},
		},
		"go without -v": {
			many(200, noise) + "Usage:\n  the failed test printed this\n--- FAIL: TestBad (0.00s)\n    a_test.go:9: got 2, want 3\n\n        with a blank line inside\n" + many(100, noise) +
				"FAIL\nFAIL\tx/y\t0.1s\nok  \tx/z\t0.2s\n?   \tx/doc\t[no test files]\nFAIL\n",
			[]string{"go test: 1 failed, in 1 of 3 packages", "the failed test printed this", "got 2, want 3", "with a blank line inside", "FAIL\tx/y"}, []string{"number 7 ", "ok  \tx/z", "omitted"},
		},
		"cargo": {
			many(200, "test a::ok_%d ... ok") + "test cart::total ... FAILED\n\nfailures:\n\n---- cart::total stdout ----\n\nthread 'cart::total' panicked at src/cart.rs:12:9:\nassertion `left == right` failed\n  left: 1\n right: 2\nnote: run with `RUST_BACKTRACE=1` environment variable to display a backtrace\n\n\nfailures:\n    cart::total\n\ntest result: FAILED. 200 passed; 1 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s\n",
			[]string{"Complete report", "src/cart.rs:12:9", "right: 2", "200 passed; 1 failed"}, []string{"ok_7 "},
		},
		"mocha": {
			many(300, "      ✔ does thing number %d of a very long list of things") + "\n  300 passing (2s)\n  1 failing\n\n  1) config\n       is off:\n\n      false !== true\n      at Context.<anonymous> (test/a.js:7:14)\n",
			[]string{"300 passing", "1 failing", "false !== true", "test/a.js:7"}, []string{"✔"},
		},
		"pytest": {
			many(200, "tests/test_a.py::test_number_%d PASSED              [ 10%%]") + "=========== FAILURES ===========\n______ test_x ______\nE   assert 1 == 2\ntests/test_a.py:9: AssertionError\n=========== 1 failed, 200 passed in 1.20s ===========\n",
			[]string{"assert 1 == 2", "1 failed, 200 passed"}, []string{"test_number_7 "},
		},
		"vitest": {
			many(200, " ✓ src/thing%d.test.ts (3 tests) 5ms and some more text") + "⎯⎯⎯⎯⎯⎯⎯ Failed Tests 1 ⎯⎯⎯⎯⎯⎯⎯\n FAIL  src/a.test.ts > adds\nAssertionError: expected 1 to be 2\n Test Files  1 failed | 200 passed (201)\n",
			[]string{"expected 1 to be 2", "Test Files  1 failed"}, []string{"thing7."},
		},
		"an error of another program stays": {
			"src/b.ts:4: error TS2304: Cannot find name 'zed'\n" + many(300, "      ✔ does thing number %d of a very long list of things") + "\n  300 passing (2s)\n  1 failing\n\n  1) x:\n      false !== true\n",
			[]string{"Cannot find name 'zed'", "false !== true"}, []string{"✔"},
		},
	}
	for name, c := range cases {
		r := Digest([]byte(c.out), DigestOptions{MaxChars: 4000})
		for _, w := range c.want {
			if !strings.Contains(r.Text, w) {
				t.Errorf("%s: missing %q in\n%s", name, w, r.Text)
			}
		}
		for _, g := range c.gone {
			if strings.Contains(r.Text, g) {
				t.Errorf("%s: %q should be gone", name, g)
			}
		}
		if len(r.Text) > 700 {
			t.Errorf("%s: %d chars:\n%s", name, len(r.Text), r.Text)
		}
	}
}

func TestReportGivesUpWhenUnsure(t *testing.T) {
	passing := many(20, "=== RUN   TestOk%d") + many(20, "--- PASS: TestOk%d (0.00s)")
	mocha := many(100, "  ✔ ok %d") + "  100 passing (1s)\n  1 failing\n\n  1) a\n"
	for name, out := range map[string]string{
		"a crash":        passing + "--- FAIL: TestBad (0.00s)\npanic: boom\n\ngoroutine 7 [running]:\n",
		"two mocha runs": mocha + mocha,
		"unfinished":     many(100, "  ✔ ok %d"),
		"no package end": passing,
		"prints a lot":   many(200, "debug: value %d") + passing + "ok  \tx\t0.1s\n",
		"go: not built":  many(100, "some test printed line %d") + "--- FAIL: TestBad (0.00s)\n    a_test.go:9: bad\nFAIL\nFAIL\tx/y\t0.1s\nFAIL\tx/z [build failed]\nFAIL\n",
		"go: a crash":    many(100, "some test printed line %d") + "--- FAIL: TestBad (0.00s)\npanic: boom [recovered]\n\ngoroutine 7 [running]:\nFAIL\tx/y\t0.1s\nFAIL\n",
		"failed outside": passing + "FAIL\nexit status 1\nFAIL\tx\t0.1s\n",
		"another error":  many(100, "  ✔ ok %d") + "src/a.go:3: error: needle\n\n  100 passing (2s)\n",
		"pytest errors":  many(100, "a.py::t%d PASSED") + "===== 100 passed, 2 errors in 1.0s =====\n",
		"not a test":     many(100, "line %d") + "Failures:\n",
	} {
		if items, _, ok := testReport(strings.Split(out, "\n"), origin{}); ok {
			t.Errorf("%s: should use the general method, got\n%s", name, joinItems(items))
		}
	}
}

// The recorded outputs of real tools.
func TestReportOnRecordedOutputs(t *testing.T) {
	for file, facts := range map[string][]string{
		"02-npm-test-fail.txt": {"1289 passing", "1 failing", "should default to false", "false !== true", "test/config.js:175"},
		"07-pytest-fail.txt":   {"test_discount_full", "assert 0.0 == 0.01", "1 failed, 402 passed"},
	} {
		raw, err := os.ReadFile("bench/corpus/" + file)
		if err != nil {
			t.Fatal(err)
		}
		r := Digest(raw, DigestOptions{MaxChars: 4000})
		if len(r.Text) > 1000 {
			t.Errorf("%s: %d chars", file, len(r.Text))
		}
		for _, f := range facts {
			if !strings.Contains(r.Text, f) {
				t.Errorf("%s: missing %q", file, f)
			}
		}
	}
}

// Many failures at once: the report gets more room, and when it doesn't fit
// either, the name of every failed test stays.
func TestLongReportKeepsEveryName(t *testing.T) {
	build := func(n int) string {
		var b strings.Builder
		b.WriteString(many(400, "      ✔ does thing number %d of a very long list of things"))
		fmt.Fprintf(&b, "\n  400 passing (2s)\n  %d failing\n\n", n)
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "  %d) suite%d\n       does the thing:\n", i, i)
			for j := 0; j < 12; j++ {
				fmt.Fprintf(&b, "      some detail of failure %d in line %d of its report\n", i, j)
			}
			b.WriteString("\n")
		}
		return b.String()
	}
	opts := DigestOptions{MaxChars: 4000, ReportChars: 8000}
	if r := Digest([]byte(build(8)), opts); !r.Report || len(r.Text) < 4000 || len(r.Text) > 8000 {
		t.Errorf("8 failures should fit whole: report %v, %d chars", r.Report, len(r.Text))
	}
	r := Digest([]byte(build(40)), opts)
	if r.Report || len(r.Text) > 8000 {
		t.Errorf("40 failures: report %v, %d chars", r.Report, len(r.Text))
	}
	for i := 1; i <= 40; i++ {
		if !strings.Contains(r.Text, fmt.Sprintf("%d) suite%d", i, i)) {
			t.Errorf("lost the name of failure %d", i)
		}
	}
	if !strings.Contains(r.Text, "40 failing") || strings.Contains(r.Text, "Complete") {
		t.Errorf("wrong header:\n%.300s", r.Text)
	}
}

func TestReportWhenEverythingPassed(t *testing.T) {
	cases := map[string][]string{
		many(40, "=== RUN   TestOk%d") + many(40, "--- PASS: TestOk%d (0.00s)") + "=== RUN   TestWin\n    a_test.go:5: only on Windows\n--- SKIP: TestWin (0.00s)\nPASS\nok  \tx/y\t0.1s\n": {
			"go test: all passed, 40 tests, 1 skipped, packages: 1.", "--- SKIP: TestWin", "ok  \tx/y\t0.1s"},
		many(200, "      ✔ does thing number %d") + "(node:1) Warning: old API\n\n  200 passing (2s)\n  3 pending\n": {
			"The tests passed", "Warning: old API", "200 passing (2s)", "3 pending"},
		many(200, "tests/test_a.py::test_%d PASSED   [ 10%%]") + "========= 200 passed, 1 warning in 0.52s =========\n": {
			"200 passed, 1 warning"},
	}
	for out, want := range cases {
		r := Digest([]byte(out), DigestOptions{MaxChars: 1000})
		for _, w := range want {
			if !strings.Contains(r.Text, w) {
				t.Errorf("missing %q in\n%s", w, r.Text)
			}
		}
		if len(r.Text) > 350 {
			t.Errorf("%d chars:\n%s", len(r.Text), r.Text)
		}
	}
}
