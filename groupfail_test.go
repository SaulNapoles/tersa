package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hundreds of tests that fail for one reason must not hide the one that fails
// for another.
func TestGroupFailures(t *testing.T) {
	repeat := func(n int, f func(i int) string) string {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			b.WriteString(f(i))
		}
		return b.String()
	}
	cases := map[string]struct {
		out  string
		want []string
	}{
		"mocha": {
			many(200, "      ✔ does thing number %d of a very long list of things") + "\n  200 passing (2s)\n  301 failing\n\n" +
				repeat(300, func(i int) string {
					return fmt.Sprintf("  %d) suite\n       with a server\n         works %d:\n     TypeError: Cannot read properties of null (reading 'port')\n      at Test.address (node_modules/supertest/lib/test.js:49:31)\n      at Context.<anonymous> (test/a.js:%d:8)\n\n", i, i, i+10)
				}) + "  301) config\n       is off:\n\n      AssertionError: values differ:\n\nfalse !== true\n\n      at Context.<anonymous> (test/config.js:175:14)\n",
			[]string{"301 failed tests with 2 different errors", "reading 'port'", "test/a.js:11", "299 more tests fail with this error", "2) suite with a server works 2 ·", "301) config", "false !== true", "test/config.js:175", "200 passing", "301 failing"},
		},
		"pytest": {
			many(200, "tests/test_a.py::test_number_%d PASSED              [ 10%%]") + "=========== FAILURES ===========\n" +
				repeat(120, func(i int) string {
					return fmt.Sprintf("______ test_db_%d ______\n\n    def test_db_%d(db):\n>       db.query(%d)\n\ntests/test_db.py:%d: \n_ _ _ _ _ _ _ _\n\n    def query(self, n):\n>       raise ConnectionError(\"no database at 127.0.0.1:%d\")\nE       ConnectionError: no database at 127.0.0.1:%d\n\nsrc/db.py:9: ConnectionError\n", i, i, i, i+4, 5000+i, 5000+i)
				}) + "______ test_total ______\n\n    def test_total():\n>       assert total() == 3\nE       assert 2 == 3\nE        +  where 2 = total()\n\ntests/test_cart.py:7: AssertionError\n=========== short test summary info ===========\n" +
				repeat(120, func(i int) string {
					return fmt.Sprintf("FAILED tests/test_db.py::test_db_%d - ConnectionError\n", i)
				}) + "FAILED tests/test_cart.py::test_total - assert 2 == 3\n=========== 121 failed, 200 passed in 1.20s ===========\n",
			[]string{"121 failed tests with 2 different errors", "ConnectionError: no database", "tests/test_db.py:5", "119 more tests", "test_db_2 · test_db_3", "test_total", "E       assert 2 == 3", "tests/test_cart.py:7", "121 failed, 200 passed"},
		},
		"unittest": {
			repeat(150, func(i int) string {
				return fmt.Sprintf("======================================================================\nERROR: test_%d (tests.A.test_%d)\n----------------------------------------------------------------------\nTraceback (most recent call last):\n  File \"/x/tests.py\", line %d, in test_%d\n    connect(%d)\nConnectionRefusedError: [Errno 61] Connection refused\n\n", i, i, i, i, i)
			}) + "======================================================================\nFAIL: test_sum (tests.B.test_sum)\n----------------------------------------------------------------------\nTraceback (most recent call last):\n  File \"/x/tests.py\", line 900, in test_sum\n    self.assertEqual(1, 2)\nAssertionError: 1 != 2\n\n----------------------------------------------------------------------\nRan 400 tests in 0.010s\n\nFAILED (failures=1, errors=150)\n",
			[]string{"151 failed tests with 2 different errors", "Connection refused", "149 more tests", "test_sum", "line 900", "1 != 2", "Ran 400 tests", "FAILED (failures=1, errors=150)"},
		},
		"cargo": {
			many(100, "test a::ok_%d ... ok") + "\nfailures:\n\n" + repeat(90, func(i int) string {
				return fmt.Sprintf("---- db::t%d stdout ----\n\nthread 'db::t%d' (%d) panicked at src/db.rs:%d:9:\ncalled `Result::unwrap()` on an `Err` value: Refused\nnote: run with `RUST_BACKTRACE=1` environment variable to display a backtrace\n\n", i, i, 4000+i, i)
			}) + "---- cart::total stdout ----\n\nthread 'cart::total' (77) panicked at src/cart.rs:12:9:\nassertion `left == right` failed\n  left: 1\n right: 2\n\n\nfailures:\n" + repeat(90, func(i int) string { return fmt.Sprintf("    db::t%d\n", i) }) + "    cart::total\n\ntest result: FAILED. 100 passed; 91 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.02s\n\nerror: test failed, to rerun pass `--lib`\n",
			[]string{"91 failed tests with 2 different errors", "`Err` value: Refused", "89 more tests", "cart::total", "src/cart.rs:12:9", "assertion `left == right` failed", "right: 2", "100 passed; 91 failed", "to rerun pass `--lib`"},
		},
		"jest": {
			many(200, "  ✓ does thing number %d of a very long list of things") + "Summary of all failing tests\n" + repeat(150, func(i int) string {
				return fmt.Sprintf("  ● api › gets %d\n\n    connect ECONNREFUSED 127.0.0.1:%d\n\n      at TCPConnectWrap.afterConnect [as oncomplete] (node:net:1555:16)\n      at Object.get (src/api.test.js:%d:3)\n\n", i, 5000+i, i)
			}) + "  ● cart › total\n\n    expect(received).toBe(expected) // Object.is equality\n\n    Expected: 3\n    Received: 2\n\n      at Object.toBe (src/cart.test.js:5:19)\n\n\nTest Suites: 2 failed, 30 passed, 32 total\nTests:       151 failed, 200 passed, 351 total\nSnapshots:   0 total\nTime:        2.1 s\n",
			[]string{"151 failed tests with 2 different errors", "ECONNREFUSED", "src/api.test.js:1", "149 more tests", "cart › total", "Expected: 3", "Received: 2", "src/cart.test.js:5", "Tests:       151 failed", "Time:"},
		},
	}
	for name, c := range cases {
		r := Digest([]byte(c.out), DigestOptions{MaxChars: 4000, ReportChars: 8000})
		for _, w := range c.want {
			if !strings.Contains(r.Text, w) {
				t.Errorf("%s: missing %q in\n%.3000s", name, w, r.Text)
			}
		}
		if len(r.Text) > 8000 || r.Report || strings.Contains(r.Text, "Complete") {
			t.Errorf("%s: %d chars, report %v", name, len(r.Text), r.Report)
		}
	}
}

// More errors than room: each one still gets its line, up to the limit.
func TestManyDifferentFailures(t *testing.T) {
	build := func(n int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n  400 passing (2s)\n  %d failing\n\n", many(400, "      ✔ does thing number %d of a very long list"), n)
		for i := 1; i <= n; i++ {
			word := strings.Repeat(string(rune('a'+i%26)), 1+i/26)
			fmt.Fprintf(&b, "  %d) suite %s\n       does it:\n     Error: the %s is missing\n%s      at Context.<anonymous> (test/%s.js:%d:3)\n\n", i, word, word, strings.Repeat("      at some.library (node_modules/lib/index.js:1:2)\n", 12), word, i)
		}
		return b.String()
	}
	for _, n := range []int{30, 60, 400} {
		r := Digest([]byte(build(n)), DigestOptions{MaxChars: 4000, ReportChars: 8000})
		if len(r.Text) > 8000 || !strings.Contains(r.Text, fmt.Sprintf("%d failing", n)) {
			t.Errorf("%d failures: %d chars\n%.300s", n, len(r.Text), r.Text)
		}
		found := 0
		for i := 1; i <= n; i++ {
			if strings.Contains(r.Text, fmt.Sprintf("%d) suite ", i)) {
				found++
			}
		}
		if found < min(n, 60) && !strings.Contains(r.Text, "more errors") {
			t.Errorf("%d failures: only %d named\n%s", n, found, r.Text)
		}
	}
}

// mayBeImportant must never say no to a line that importantRe matches.
func TestQuickLookAgreesWithTheRegexp(t *testing.T) {
	files, _ := filepath.Glob("bench/corpus/*.txt")
	if len(files) < 5 {
		t.Fatal("no recorded outputs")
	}
	lines := strings.Split(`E   assert 1 == 2
error: x
Error[E0308]: mismatched
WARNING: old
npm ERR! code
✗ bad
✖ bad
❌ bad
Traceback (most recent call last):
thread 'main' panicked
panic
Segmentation Fault
Core Dumped
3 failures
12 errors
Exit code 2
exit status 1
No such file or directory
Permission denied
bash: x: command not found
'x' is not recognized as an internal
    at foo (a.js:3:4)
	at com.x.Y(Y.java:12)
  File "a.py", line 3
src/a.rs:12
java.lang.NullPointerException
FATAL
FAIL x
src/a.ts(3,4): error TS2304: Cannot find name
Program.cs(1,2): error CS1002: ; expected
   12:5   error  Missing semicolon  semi
npm error code ERESOLVE
at X.Y() in /x/Y.cs:line 12
  Failed MyTests.Adds [12 ms]
not ok 3 - adds
(fail) adds [0.1ms]
 3/5 Test #3: adds ....***Failed    0.01 sec
main.c:(.text+0x1): undefined reference to `+"`foo'"+`
Undefined symbols for architecture x86_64
CONFLICT (content): Merge conflict in a.txt
test/a_test.exs:5`, "\n")
	for _, l := range lines {
		if !importantRe.MatchString(l) {
			t.Errorf("should be important: %q", l)
		}
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, clean(b)...)
	}
	n := 0
	for _, l := range lines {
		if importantRe.MatchString(l) {
			if n++; !mayBeImportant(l) {
				t.Errorf("missed %q", l)
			}
		}
	}
	if n < 50 {
		t.Errorf("only %d important lines to check", n)
	}
}

func grouped(t *testing.T, text string, limit int) string {
	t.Helper()
	items := []item{{text: "title"}}
	for _, l := range strings.Split(text, "\n") {
		items = append(items, item{text: l})
	}
	out, ok := groupFailures(items, limit)
	if !ok {
		t.Fatal("not grouped")
	}
	return out
}

func TestGroupsSayWhatDiffers(t *testing.T) {
	jest := func(n int) string {
		var b strings.Builder
		b.WriteString("FAIL src/cart.test.js\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "  ● Cart › adds %d\n\n    expect(received).toBe(expected) // Object.is equality\n\n    Expected: 3\n    Received: %d\n\n      at Object.toBe (src/cart.test.js:%d:9)\n\n", i, i+100, i+10)
		}
		return b.String() + fmt.Sprintf("Test Suites: 1 failed, 1 total\nTests:       %d failed, %d total\n", n, n)
	}
	few := grouped(t, jest(5), 8000)
	for _, want := range []string{"Received: 100", "Received: 104", "FAIL src/cart.test.js"} {
		if !strings.Contains(few, want) {
			t.Errorf("no %q:\n%s", want, few)
		}
	}
	if strings.Contains(few, "with this error:") {
		t.Errorf("different values are not the same error:\n%s", few)
	}
	if many := grouped(t, jest(80), 3000); !strings.Contains(many, "79 more tests fail with this error, with other numbers") {
		t.Errorf("80 failures:\n%s", many)
	}

	vitest := grouped(t, " FAIL  a.test.ts > one\n FAIL  a.test.ts > two\n FAIL  a.test.ts > three\nTypeError: total is not a function\n ❯ src/a.ts:3:4\n\n Tests  3 failed (3)", 4000)
	if !strings.Contains(vitest, "2 more tests fail with this error") || strings.Count(vitest, "total is not a function") != 1 {
		t.Errorf("vitest:\n%s", vitest)
	}

	goTest := grouped(t, "--- FAIL: TestA (0.00s)\n    a_test.go:3: wrong\n--- FAIL: TestB (0.00s)\n    a_test.go:9: bad\n--- FAIL: TestC (0.00s)\n    a_test.go:12: ugly\nFAIL\nFAIL\texample.com/a\t0.01s\nlint: unused variable", 4000)
	if !strings.Contains(goTest, "3 ") || strings.Contains(goTest, "4 ") || !strings.Contains(goTest, "FAIL\texample.com/a") || !strings.Contains(goTest, "unused variable") {
		t.Errorf("go test:\n%s", goTest)
	}
}

// go test prints totals after each package, and then the failures of the next.
func TestGroupsOfSeveralPackages(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "--- FAIL: TestA%d (0.00s)\n    a_test.go:%d: connection refused\n", i, i+1)
	}
	b.WriteString("FAIL\nFAIL\texample.com/a\t0.5s\n")
	errs := []string{"nil pointer in session handler", "wrong total: got 41 want 42", "permissions are 0644, want 0600"}
	for i, e := range errs {
		fmt.Fprintf(&b, "--- FAIL: TestB%d (0.00s)\n    b_test.go:7: %s\n", i+1, e)
	}
	b.WriteString("FAIL\nFAIL\texample.com/b\t0.5s\nFAIL")
	text := grouped(t, b.String(), 4000)
	if !strings.HasPrefix(text, "63 failed tests with 4 different errors") {
		t.Errorf("wrong count:\n%s", text)
	}
	for i, e := range errs {
		if want := fmt.Sprintf("--- FAIL: TestB%d (0.00s)\n    b_test.go:7: %s", i+1, e); !strings.Contains(text, want) {
			t.Errorf("no %q:\n%s", want, text)
		}
	}
}
