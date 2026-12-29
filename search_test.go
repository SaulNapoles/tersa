package main

import (
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strings"
	"testing"
)

// matches makes the output of grep -rn, sorted by file and line.
func matches(r *rand.Rand, files, each int) (lines []string) {
	for f := 0; f < files; f++ {
		line := 0
		for n := 1 + r.Intn(2*each-1); n > 0; n-- {
			line += 1 + r.Intn(40)
			lines = append(lines, fmt.Sprintf("./src/part%d/módulo.go:%d:%sfunc ñandú%d(%s) {", f, line, strings.Repeat("\t", r.Intn(4)), r.Intn(9999), strings.Repeat("a int, ", r.Intn(20))))
		}
	}
	return lines
}

func TestSearchKeepsEveryMatch(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	placeRe := regexp.MustCompile(`^(\S+):(\d+):(.*)$`)
	whole, many := 0, 0
	for i := 0; i < 200; i++ {
		lines := matches(r, 1+r.Intn(60), 1+r.Intn(20))
		if len(lines) < 30 {
			continue
		}
		limit := 4000 + r.Intn(12000)
		text, complete, ok := searchDigest(lines, limit)
		if !ok {
			t.Fatalf("%d matches in %d characters: nothing", len(lines), limit)
		}
		if !complete {
			many++
			sum := 0
			for _, m := range regexp.MustCompile(`(?m)^\./\S+(?: \((\d+)\)|:\d+:.*)$`).FindAllStringSubmatch(text, -1) {
				n := 1
				if m[1] != "" {
					fmt.Sscan(m[1], &n)
				}
				sum += n
			}
			if sum != len(lines) && !strings.Contains(text, "and the first ones:") || len(text) > limit/2 {
				t.Fatalf("%d matches of %d, %d characters of %d:\n%s", sum, len(lines), len(text), limit/2, text)
			}
			continue
		}
		whole++
		if len(text) > limit {
			t.Fatalf("%d characters, and the most is %d", len(text), limit)
		}
		var got []string
		file := ""
		for _, l := range strings.Split(text, "\n")[1:] {
			if strings.HasPrefix(l, "  ") {
				l = file + ":" + l[2:]
			} else if !placeRe.MatchString(l) {
				file = l
				continue
			}
			got = append(got, l)
		}
		if len(got) != len(lines) {
			t.Fatalf("%d matches, and there were %d:\n%s", len(got), len(lines), text)
		}
		for j, l := range lines {
			a, b := placeRe.FindStringSubmatch(l), placeRe.FindStringSubmatch(got[j])
			if b == nil || a[1] != b[1] || a[2] != b[2] || !strings.HasPrefix(strings.TrimSpace(a[3]), strings.TrimSuffix(b[3], "…")) {
				t.Fatalf("%q became %q", l, got[j])
			}
		}
	}
	if whole < 40 || many < 20 {
		t.Errorf("%d whole and %d with too many: too few of one kind", whole, many)
	}
}

func TestSearchOfOtherKinds(t *testing.T) {
	many := func(format string) (out []string) {
		for i := 1; i <= 300; i++ {
			out = append(out, fmt.Sprintf(format, i))
		}
		return out
	}
	long := strings.Repeat("x", 90)
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"one file":   {many("%d:    return value " + long), "All the 300 matches. The text of each one is cut at 40 characters:\n1:return value xxxxxxxxxxxxxxxxxxxxxxxxxx…\n2:"},
		"no numbers": {many("lib/a.js:  call(%d) " + long), "All the 300 matches. The text of each one is cut at 40 characters:\nlib/a.js\n  call(1) "},
		"windows":    {many(`C:\src\a.js:%d:call() ` + long), "All the 300 matches. The text of each one is cut at 40 characters:\nC:\\src\\a.js\n  1:call() "},
	} {
		if text, complete, ok := searchDigest(c.lines, 16000); !ok || !complete || !strings.HasPrefix(text, c.want) {
			t.Errorf("%s: complete %v, ok %v:\n%.200s\nand it should be:\n%s", name, complete, ok, text, c.want)
		}
	}
	for name, lines := range map[string][]string{
		"the time in a log": many("12:34:56 request %d " + long),
		"with context":      append(many("a.go:%d:x "+long), many("a.go-%d-y "+long)...),
		"something else":    many("result %d " + long),
		"too many in a log": many("%d:request " + long),
		"a few":             many("a.go:%d:x " + long)[:20],
	} {
		if text, _, ok := searchDigest(lines, 4000); ok {
			t.Errorf("%s taken for matches:\n%.200s", name, text)
		}
	}
}

func TestSearchInTheHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	lines := matches(rand.New(rand.NewSource(2)), 40, 8)
	raw := strings.Join(lines, "\n") + "\n"
	out, _, ok := shrink(result{cmd: "grep -rn 'func ' --include='*.go' .", stdout: raw})
	if len(raw) < searchBudget || !ok || !strings.HasPrefix(out, fmt.Sprintf("All the %d matches in 40 files.", len(lines))) || !strings.Contains(out, "\n[whole output, to count or filter: `") {
		t.Errorf("%d characters, ok %v:\n%.200s", len(raw), ok, out)
	}
	// the same text from something that is not a search is not cut that way
	if out, _, _ := shrink(result{cmd: "./my-report", stdout: raw}); strings.HasPrefix(out, "All the ") {
		t.Errorf("%.200s", out)
	}
	// and what a search finds in saved reports is not a report
	var found strings.Builder
	for _, f := range []string{"02-npm-test-fail.txt", "05-go-test-verbose.txt", "06-go-build-error.txt", "07-pytest-fail.txt"} {
		data, err := os.ReadFile("bench/corpus/" + f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			fmt.Fprintf(&found, "logs/%s:%d:%s\n", f, i+1, l)
		}
	}
	for _, cmd := range []string{"grep -rn '' logs", "cd logs && grep -rn '' . | sort"} {
		if out, _, ok := shrink(result{cmd: cmd, stdout: found.String()}); !ok || !strings.Contains(strings.SplitN(out, "\n", 2)[0], " matches in 4 files. ") {
			t.Errorf("%s: %v\n%.300s", cmd, ok, out)
		}
	}
}

func TestSearches(t *testing.T) {
	for cmd, want := range map[string]bool{
		"grep -rn foo src":                    true,
		"cd web && LC_ALL=C grep -rn foo .":   true,
		"rg -n 'foo|bar' src | head -500":     true,
		"/usr/bin/grep -rnE 'a|b' . | sort":   true,
		"git grep -n foo":                     true,
		"git -C web grep -n foo":              true,
		"grep -rn foo a; grep -rn bar b":      true,
		"make 2>&1 | grep error":              false,
		"npm test && grep -rn foo src":        false,
		"git log --grep foo":                  false,
		"git":                                 false,
		"python3 -c 'print(1)'":               false,
		"find . -name '*.go' | xargs grep -n": false,
		"":                                    false,
	} {
		if searches(cmd) != want {
			t.Errorf("%q: %v", cmd, !want)
		}
	}
}
