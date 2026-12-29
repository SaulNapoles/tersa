package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func showed(args ...string) (stdout, stderr string, code int) {
	var out, errs bytes.Buffer
	code = showCommand(args, &out, &errs)
	return out.String(), errs.String(), code
}

func TestShowSaysOnStderrWhatIsMissing(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var lines []string
	for i := 0; i < 2000; i++ {
		lines = append(lines, fmt.Sprintf("├── package-%d@1.0.0", i))
	}
	id := saveOutput("$ npm ls --all", lines)

	out, errs, code := showed(id)
	if code != 0 || len(out) > 12200 || !strings.Contains(out, "[stopped at line ") {
		t.Fatalf("code %d, %d chars", code, len(out))
	}
	// what is shown and what is missing add up to the whole output
	shown := 0
	for _, m := range regexp.MustCompile(`(?m)^\d+: (.*)$`).FindAllStringSubmatch(out, -1) {
		shown += utf8.RuneCountInString(m[1]) + 1
	}
	missing := utf8.RuneCountInString(strings.Join(lines, "\n")) + 1 - shown
	if !strings.HasPrefix(errs, fmt.Sprintf("tersa: %d characters are missing", missing)) || !strings.Contains(errs, selfCommand()+" show "+id+" --all") {
		t.Fatalf("%d missing, but it says: %s", missing, errs)
	}

	// also for a range or a search that doesn't fit
	for _, args := range [][]string{{id, "-l", "1-1900"}, {id, "-g", "package"}} {
		if _, errs, _ := showed(args...); !strings.Contains(errs, "characters are missing") {
			t.Errorf("%v: no warning", args)
		}
	}
	// and nothing to say when it fits
	for _, args := range [][]string{{id, "-l", "1-20"}, {id, "-g", "package-77@"}, {id, "-g", "nothing"}} {
		if _, errs, code := showed(args...); errs != "" || code != 0 {
			t.Errorf("%v: code %d, %s", args, code, errs)
		}
	}
}

func TestShowWarnsOfLongLines(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	id := saveOutput("$ x", []string{strings.Repeat("a", 5000)})
	if _, errs, _ := showed(id); !strings.Contains(errs, "characters are missing") {
		t.Fatalf("no warning: %q", errs)
	}
}

func TestShowAll(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var lines []string
	for i := 0; i < 5000; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	lines = append(lines, strings.Repeat("long ", 1000))
	id := saveOutput("$ x", lines)
	for _, args := range [][]string{{id, "--all"}, {"--all", id}, {id, "--all", "-max", "100"}} {
		out, errs, code := showed(args...)
		if code != 0 || errs != "" || out != strings.Join(lines, "\n")+"\n" {
			t.Errorf("%v: code %d, %d chars, %s", args, code, len(out), errs)
		}
	}
	for _, args := range [][]string{{}, {"--all"}, {id, "--all", "-g", "x"}, {id, "--all", "-l", "1-2"}, {"00000000", "--all"}} {
		if out, errs, code := showed(args...); code == 0 || out != "" || errs == "" {
			t.Errorf("%v must fail: code %d, %d chars", args, code, len(out))
		}
	}
}

func TestVersionIsTheLastOfTheChangelog(t *testing.T) {
	for _, f := range []string{"CHANGELOG.md", "CHANGELOG.es.md"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^## (\S+)`).FindSubmatch(b)
		if m == nil || string(m[1]) != version {
			t.Errorf("%s starts with %s, but this is %s", f, m, version)
		}
	}
}

// Hooks end right after they save an output: what is old has to be gone by then.
func TestOldFilesAreGoneAfterSaving(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	old := time.Now().Add(-storeMaxAge - time.Hour)
	leave := func(file string, at time.Time) string {
		put(t, file, "export TOKEN=x\n", 0o600)
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
		return file
	}
	ended := exec.Command("go", "version")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	sessions := filepath.Join(homeDir(), "sessions")
	gone := []string{
		leave(filepath.Join(storeDir(), "00000001.log"), old),
		leave(filepath.Join(sessions, fmt.Sprintf("%d-00000001.env", ended.Process.Pid)), old),
		leave(filepath.Join(sessions, fmt.Sprintf("%d-00000001-tmp-00000002.cwd", ended.Process.Pid)), old),
	}
	kept := []string{
		leave(filepath.Join(storeDir(), "00000002.log"), time.Now()),
		leave(filepath.Join(sessions, fmt.Sprintf("%d-00000003.env", os.Getpid())), old), // a server that is still open
		leave(filepath.Join(sessions, fmt.Sprintf("%d-00000004.env", ended.Process.Pid)), time.Now()),
	}
	if saveOutput("$ x", []string{"a"}) == "" {
		t.Fatal("not saved")
	}
	for _, f := range gone {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s is still there", f)
		}
	}
	for _, f := range kept {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s was deleted", f)
		}
	}
}

func TestHalfACopyIsNotACopy(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.log")
	put(t, file, "", 0o600)
	f, err := os.Open(file) // only to read: writing fails, as on a full disk
	if err != nil {
		t.Fatal(err)
	}
	if writeOutput(f, "$ x", []string{"a"}) {
		t.Error("it says that it was saved")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the file is still there")
	}
}
