package main

import (
	"fmt"
	"strings"
	"testing"
)

func fakeLog(n int, extra string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "commit %040x\nMerge: 1234567 89abcde\nAuthor: Ana %d <ana@example.com>\nDate:   Sun Apr 7 12:17:%02d 2024 -0700\n\n    Subject number %d\n\n    A long explanation of why.\n    Author: not this one\n\n lib/a.js | 2 +-\n%s 3 files changed, 9 insertions(+)\n\n", 0xabc0000+i, i, i%60, i, extra)
	}
	return b.String()
}

func TestGitLogKeepsEveryCommit(t *testing.T) {
	r := Digest([]byte(fakeLog(40, "")), DigestOptions{MaxChars: 4000})
	if !r.Report || len(r.Text) > 4000 || !strings.HasPrefix(r.Text, fmt.Sprintf("commit %040x\n", 0xabc0000)) || !strings.Contains(r.Text, "The other 39 commits") {
		t.Fatalf("%d chars:\n%s", len(r.Text), r.Text)
	}
	for i := 1; i < 40; i++ {
		if !strings.Contains(r.Text, fmt.Sprintf("2024-04-07 Ana %d: Subject number %d · files: 3", i, i)) {
			t.Fatalf("lost commit %d:\n%s", i, r.Text)
		}
	}
	// more than what fits: still within the budget
	r = Digest([]byte(fakeLog(400, "")), DigestOptions{MaxChars: 4000})
	if r.Report || len(r.Text) > 4000 || !strings.Contains(r.Text, "The other 399 commits") || !strings.Contains(r.Text, "omitted") {
		t.Fatalf("report=%v %d chars:\n%s", r.Report, len(r.Text), r.Text)
	}
}

func TestGitLogGivesUp(t *testing.T) {
	for name, log := range map[string]string{
		"patch":        fakeLog(40, "diff --git a/x b/x\n"),
		"few":          fakeLog(3, ""),
		"other text":   "On branch main\n" + fakeLog(40, ""),
		"other format": strings.ReplaceAll(fakeLog(40, ""), "Author: Ana", "Author Ana"),
	} {
		if _, ok := gitLogDigest(strings.Split(log, "\n"), origin{}); ok {
			t.Error(name)
		}
	}
}

func TestGitLogSaysThatTheNewestIsCut(t *testing.T) {
	log := fakeLog(40, "")
	long := strings.Replace(log, "    A long explanation of why.\n", strings.Repeat("    Why.\n", 20), 1)
	r := Digest([]byte(long), DigestOptions{MaxChars: 5000})
	// 7 lines before, 20 of the message, 4 after: 15 stay, and the last one too
	if want := "··· [15 more lines of this commit omitted] ···\n 3 files changed, 9 insertions(+)\nThe other 39 commits"; !strings.Contains(r.Text, want) {
		t.Errorf("no %q in\n%s", want, r.Text)
	}
	if r = Digest([]byte(log), DigestOptions{MaxChars: 5000}); strings.Contains(r.Text, "omitted") {
		t.Errorf("nothing is cut here:\n%s", r.Text)
	}
}

func TestGitLogAndAnotherCommand(t *testing.T) {
	for name, after := range map[string]string{
		"status": "On branch main\nnothing to commit\n", "lint": "\nsrc/a.ts(3,7): error TS2322: wrong type\n", "names": "\nsrc/a.go\n",
	} {
		if _, ok := gitLogDigest(strings.Split(fakeLog(40, "")+after, "\n"), origin{}); ok {
			t.Errorf("%s: it was taken for a part of the log", name)
		}
	}
}

// Without --stat, the files that come after the last message are not of the log.
func TestPlainGitLogAndAnotherCommand(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "commit %040x\nAuthor: Ana <ana@example.com>\nDate:   Sun Apr 7 10:00:00 2024 +0000\n\n    Subject %d\n\n    %s\n", i, i, strings.Repeat("why it changed ", 12))
		if i < 40 {
			b.WriteString("\n")
		}
	}
	log := b.String()
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	if text := shorten(t, result{cmd: "git log -n 40", stdout: log}); !strings.Contains(text, "The other 39 commits") || strings.Contains(text, "files:") {
		t.Fatalf("the log alone:\n%s", text)
	}
	stat := " src/file.go | 12 ++--\n src/other.go | 3 +\n 2 files changed, 10 insertions(+), 5 deletions(-)\n"
	text := shorten(t, result{cmd: "git log -n 40; git diff --stat", stdout: log + stat})
	if !strings.Contains(text, stat) || strings.Contains(text, "files: 2") {
		t.Errorf("git diff --stat:\n%s", text)
	}
	if text = shorten(t, result{cmd: "git log -n 40; echo; git diff --stat", stdout: log + "\n" + stat}); !strings.Contains(text, stat) || strings.Contains(text, "files: 2") {
		t.Errorf("with an empty line between them:\n%s", text)
	}
	done := "    Finished `release` profile [optimized] target(s) in 3s"
	if text = shorten(t, result{cmd: "git log -n 40; cargo build", stdout: log + done + "\n"}); !strings.Contains(text, done) {
		t.Errorf("cargo build:\n%s", text)
	}
}
