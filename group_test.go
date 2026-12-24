package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestGrepMatchesGroupedWithoutLoss(t *testing.T) {
	var b strings.Builder
	for f := 0; f < 5; f++ {
		for i := 1; i <= 40; i++ {
			fmt.Fprintf(&b, "internal/some/long/folder/file%d.go:%d:call%dx%d()\n", f, i, f, i)
		}
	}
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 6000})
	if strings.Contains(d.Text, "omitted") {
		t.Fatalf("should fit without omissions:\n%s", d.Text)
	}
	for f := 0; f < 5; f++ {
		if !strings.Contains(d.Text, fmt.Sprintf("folder/file%d.go\n", f)) {
			t.Errorf("file%d missing", f)
		}
		for i := 1; i <= 40; i++ {
			if !strings.Contains(d.Text, fmt.Sprintf("  %d:call%dx%d()", i, f, i)) {
				t.Errorf("match %d:%d missing", f, i)
			}
		}
	}
}

func TestPathsGroupedByFolder(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&b, "/very/long/path/to/a/folder/name%d.go\n", i)
	}
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 3000})
	if !strings.Contains(d.Text, "/very/long/path/to/a/folder/ (150):") {
		t.Fatal(d.Text)
	}
	names := strings.Fields(d.Text)
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	for i := 0; i < 150; i++ {
		if !seen[fmt.Sprintf("name%d.go", i)] {
			t.Errorf("name%d.go missing", i)
		}
	}
}

func TestPassingTestsFolded(t *testing.T) {
	var b strings.Builder
	words := strings.Fields("alpha beta gamma delta epsilon zeta eta theta iota kappa")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "  ✔ should %s the %s %s\n", words[i%10], words[(i/10)%10], words[(i/100)%10])
	}
	b.WriteString("  1) should fail here\n  400 passing\n  1 failing\n")
	d := Digest([]byte(b.String()), DigestOptions{MaxChars: 2000})
	if len(d.Text) > 400 || !strings.Contains(d.Text, "should fail here") || !strings.Contains(d.Text, "398 more lines that report success (lines 2-399)") {
		t.Fatal(d.Text)
	}
}
