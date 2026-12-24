package main

import (
	"fmt"
	"strings"
	"testing"
)

// one line for each number from 0 to n-1, with the number in it
func each(n int, f func(i int) string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(f(i))
	}
	return b.String()
}

func TestProblemReport(t *testing.T) {
	cases := map[string]struct {
		out        string
		want, gone []string
	}{
		"tsc": {
			"src/total.ts(3,7): error TS2322: Type 'string' is not assignable to type 'number'.\nsrc/mail.ts(7,4): error TS2322: Type 'A' is not assignable to type 'B'.\n  Property 'id' is missing in type 'A'.\n" +
				each(60, func(i int) string {
					return fmt.Sprintf("src/view%d.ts(%d,12): error TS2339: Property 'name' does not exist on type 'User'.\nsrc/view%d.ts(%d,30): error TS2339: Property 'name' does not exist on type 'User'.\n", i/2, i+5, i/2, i+5)
				}),
			[]string{"122 errors in 32 files, 3 different", "every place", "Type 'string' is not assignable to type 'number'.\n  at src/total.ts 3:7", "Property 'id' is missing", "at src/mail.ts 7:4", "'User'. [×120]", "src/view0.ts 5:12 5:30 6:12 6:30 · src/view1.ts 7:12", "src/view29.ts 63:12 63:30 64:12 64:30"},
			[]string{"omitted"},
		},
		"tsc --pretty": {
			each(40, func(i int) string {
				return fmt.Sprintf("src/v%d.ts:%d:12 - error TS2339: Property 'name' does not exist on type 'User'.\n\n%d   return u.name;\n             ~~~~\n\n", i, i+5, i+5)
			}) + "\nFound 40 errors in 40 files.\n\nErrors  Files\n" + each(40, func(i int) string { return fmt.Sprintf("     1  src/v%d.ts:%d\n", i, i+5) }),
			[]string{"40 errors in 40 files, 1 different", "5   return u.name;", "src/v39.ts 44:12", "Found 40 errors"},
			[]string{"6   return u.name;", "Errors  Files"},
		},
		"eslint": {
			each(20, func(i int) string {
				return fmt.Sprintf("/home/x/project/src/v%d.js\n   1:1   error    Missing semicolon                 semi\n  12:10  warning  'x' is defined but never used     no-unused-vars\n\n", i)
			}) + "/home/x/project/src/odd.js\n  3:1  error  Parsing error: Unexpected token\n\n✖ 41 problems (21 errors, 20 warnings)\n  20 errors and 0 warnings potentially fixable with the `--fix` option.\n",
			[]string{"21 errors and 20 warnings in 21 files, 3 different", "(paths start at /home/x/project/src/)", "error Parsing error: Unexpected token\n  at odd.js 3:1", "error Missing semicolon (semi) [×20]\n  at v0.js 1:1 · v1.js 1:1", "(no-unused-vars) [×20]", "✖ 41 problems (21 errors"},
			nil,
		},
		"mypy": {
			each(30, func(i int) string {
				return fmt.Sprintf("app/m%d.py:%d: error: Incompatible return value type (got \"None\", expected \"str\")  [return-value]\n", i%3, i+1)
			}) + "app/m1.py:90: error: Name \"zed\" is not defined  [name-defined]\nFound 31 errors in 3 files (checked 40 source files)\n",
			[]string{"31 errors in 3 files, 2 different", "Name \"zed\" is not defined", "at app/m1.py 90", "app/m0.py 1 4 7", "Found 31 errors"},
			nil,
		},
		"ruff": {
			each(30, func(i int) string {
				return fmt.Sprintf("app/m%d.py:%d:1: E501 Line too long\n", i%3, i+1)
			}) + "app/m1.py:90:4: F821 Undefined name `zed`\nFound 31 errors.\n",
			[]string{"31 problems in 3 files, 2 different", "F821 Undefined name `zed`\n  at app/m1.py 90:4", "E501 Line too long [×30]"},
			nil,
		},
		"make": {
			each(40, func(i int) string {
				return fmt.Sprintf("cc -Wall -c a%d.c -o a%d.o\na%d.c: In function 'main':\na%d.c:%d:13: warning: unused variable 'x' [-Wunused-variable]\nint x = 1;\n    ^\n1 warning generated.\n", i, i, i, i, i+1)
			}) + "cc -o app a0.o\nUndefined symbols for architecture x86_64:\n  \"_needle\", referenced from:\nld: symbol(s) not found\nmake: *** [app] Error 1\n",
			[]string{"40 warnings in 40 files, 1 different", "int x = 1;", "a39.c 40:13", "Undefined symbols", "_needle", "make: *** [app] Error 1", "other lines, without errors"},
			[]string{"cc -Wall -c a7.c", "In function"},
		},
		"msbuild": {
			strings.Repeat(each(12, func(i int) string {
				return fmt.Sprintf("  C:\\src\\V%d.cs(%d,5): error CS1002: ; expected [C:\\src\\App.csproj]\n", i, i+1)
			}), 2) + "    12 Error(s)\n",
			[]string{"12 errors in 12 files, 1 different", "error CS1002: ; expected [×12]", "V11.cs 12:5"},
			[]string{"csproj"},
		},
	}
	for name, c := range cases {
		text, _, ok := problemReport(clean([]byte(c.out)), 8000)
		if !ok {
			t.Errorf("%s: not understood", name)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: missing %q in\n%s", name, w, text)
			}
		}
		for _, g := range c.gone {
			if strings.Contains(text, g) {
				t.Errorf("%s: %q should be gone from\n%s", name, g, text)
			}
		}
	}
}

// What is not a list of problems, or would hide something, goes another way.
func TestProblemReportGivesUp(t *testing.T) {
	warnings := each(20, func(i int) string { return fmt.Sprintf("a%d.c:%d:13: warning: unused variable 'x'\n", i, i+1) })
	for name, out := range map[string]string{
		"few problems":  "a.go:3:4: undefined: x\n" + many(50, "line %d"),
		"grep":          each(50, func(i int) string { return fmt.Sprintf("src/a.go:%d:\treturn foo(%d)\n", i, i) }),
		"rg --column":   each(50, func(i int) string { return fmt.Sprintf("src/a.go:%d:5:    return foo(%d)\n", i, i) }),
		"all different": each(50, func(i int) string { return fmt.Sprintf("src/a.go:%d:5: undefined: name%d\n", i, i) }),
		"tests too":     warnings + each(30, func(i int) string { return fmt.Sprintf("--- FAIL: Test%d\n", i) }),
		"a long log":    warnings + many(900, "request %d served"),
		"times":         each(50, func(i int) string { return fmt.Sprintf("server.log:12:%02d: started\n", i) }),
	} {
		if text, _, ok := problemReport(clean([]byte(out)), 8000); ok {
			t.Errorf("%s:\n%.500s", name, text)
		}
	}
}

// Thousands of problems: every message stays, and the positions get shorter
// until they fit.
func TestProblemReportFits(t *testing.T) {
	out := each(3000, func(i int) string {
		return fmt.Sprintf("src/folder%d/file%d.js:%d:1: error: Missing semicolon number %d\n", i%7, i%200, i, i%25)
	}) + "src/odd.js:3:1: error: Unexpected token\n"
	for _, limit := range []int{4000, 8000, 20000, 200000} {
		text, complete, ok := problemReport(clean([]byte(out)), limit)
		if !ok || len(text) > limit || complete != (limit == 200000) {
			t.Fatalf("limit %d: %v, complete %v, %d chars", limit, ok, complete, len(text))
		}
		if !strings.Contains(text, "at src/odd.js 3:1") || strings.Count(text, "[×120]") != 25 {
			t.Errorf("limit %d: lost a message:\n%.600s", limit, text)
		}
		if complete != strings.Contains(text, "every place") {
			t.Errorf("limit %d: wrong title: %.200s", limit, text)
		}
	}
	if _, _, ok := problemReport(clean([]byte(out)), 300); ok {
		t.Error("there is no room for it")
	}
}
