package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCleanANSIAndProgress(t *testing.T) {
	raw := "\x1b[32mok\x1b[0m\n 10%\r 50%\r100% done\nback\bspace\n\n\n"
	got := clean([]byte(raw))
	want := []string{"ok", "100% done", "bacspace"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("clean = %q, want %q", got, want)
	}
}

func TestSmallOutputUnchanged(t *testing.T) {
	raw := "line 1\nline 2\nline 3\n"
	d := Digest([]byte(raw), DigestOptions{MaxChars: 6000})
	if d.Text != "line 1\nline 2\nline 3" || d.Truncated {
		t.Fatalf("got %q truncated=%v", d.Text, d.Truncated)
	}
}

func TestNumbersNotFoldedUnderBudget(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 6000})
	if strings.Count(d.Text, "\n") != 49 {
		t.Fatalf("data lines must survive when under budget: %q", d.Text)
	}
}

func TestRepeatsFolded(t *testing.T) {
	raw := strings.Repeat("same\n", 10) + "end\n"
	d := Digest([]byte(raw), DigestOptions{MaxChars: 6000})
	if d.Text != "same  [×10]\nend" {
		t.Fatalf("got %q", d.Text)
	}
}

func TestErrorsSurviveTruncation(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 4000; i++ {
		fmt.Fprintf(&b, "compiling module_%c%c ok\n", 'a'+i%26, 'a'+(i/26)%26)
		if i == 1777 {
			b.WriteString("src/payments/charge.go:88:14: error: cannot use amount (type int) as float64\n")
		}
		if i == 2500 {
			b.WriteString("    at Object.<anonymous> (/app/test/user.test.js:42:7)\n")
		}
	}
	b.WriteString("BUILD FAILED in 12s\n")
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 3000})
	for _, want := range []string{"charge.go:88:14", "user.test.js:42", "BUILD FAILED", "compiling module_aa ok", "omitted] ···"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("digest lost %q", want)
		}
	}
	if d.OutChars > 3000 {
		t.Errorf("over budget: %d", d.OutChars)
	}
	if !d.Truncated {
		t.Error("should be marked truncated")
	}
}

func TestGapMarkersPointToRightLines(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&b, "row %d of the table with some text %s\n", i, strings.Repeat("x", i%7))
	}
	lines := clean([]byte(b.String()))
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 2000})
	// every marker range must be exactly the lines that are missing
	for _, l := range strings.Split(d.Text, "\n") {
		var from, to int
		if n, _ := fmt.Sscanf(strings.TrimPrefix(l, "··· [líneas "), "%d-%d", &from, &to); n == 2 {
			if strings.Contains(d.Text, lines[from-1]+"\n") || strings.Contains(d.Text, "\n"+lines[to-1]+"\n") {
				t.Fatalf("marker %d-%d covers a line that is shown", from, to)
			}
			if from > 1 && !strings.Contains(d.Text, lines[from-2]) {
				t.Fatalf("line before gap %d missing", from-1)
			}
		}
	}
}

func TestLongLineShortened(t *testing.T) {
	raw := strings.Repeat("a", 50000)
	d := Digest([]byte(raw), DigestOptions{MaxChars: 1000})
	if len(d.Text) > 1000 || !strings.Contains(d.Text, "chars]") {
		t.Fatalf("len=%d text=%q", len(d.Text), d.Text[:80])
	}
}

func TestJSONSkeleton(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < 2000; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"user%d","tags":["a","b"]}`, i, i)
	}
	b.WriteString(`],"total":2000,"next":null}`)
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 2000})
	for _, want := range []string{"items: list (2000 items)", "total: 2000", "name: \"user0\""} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("skeleton missing %q in:\n%s", want, d.Text)
		}
	}
}

func TestInvalidUTF8(t *testing.T) {
	d := Digest([]byte("ok \xff\xfe bad\n"), DigestOptions{MaxChars: 100})
	if !strings.Contains(d.Text, "ok") {
		t.Fatal(d.Text)
	}
}

func TestShareBudget(t *testing.T) {
	a := shareBudget([]int{100, 100, 50000}, 10000)
	if a[0] != 300 || a[1] != 300 || a[2] != 9800 {
		t.Fatalf("got %v", a)
	}
}
