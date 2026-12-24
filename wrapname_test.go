package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSecondName(t *testing.T) {
	for arg, want := range map[string]bool{"tersa-wrap": true, "/usr/local/bin/tersa-wrap": true, `C:/x/Tersa-Wrap.EXE`: true, "tersa": false, "/x/tersa-wrap/tersa": false} {
		if calledAsWrap(arg) != want {
			t.Errorf("%s: want %v", arg, want)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("needs symbolic links")
	}
	dir := t.TempDir()
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.Symlink(selfPath(), filepath.Join(dir, "tersa")); err != nil {
		t.Fatal(err)
	}
	if got := wrapperCommand(); got != "tersa wrap" {
		t.Errorf("before installing: %s", got)
	}
	link := filepath.Join(dir, "tersa-wrap")
	_ = os.Symlink("/nowhere/tersa", link) // left by a tersa that is gone
	for i := 0; i < 2; i++ {
		if err := linkWrapper(); err != nil {
			t.Fatal(err)
		}
	}
	if got := wrapperCommand(); got != "tersa-wrap" {
		t.Errorf("after installing: %s", got)
	}
	if got, ok := rewriteCommand("cd web && make -j4 || true", rewriteOpts{goos: runtime.GOOS}); !ok || got != "cd web && tersa-wrap make -j4 || true" {
		t.Errorf("%q", got)
	}
	if _, ok := rewriteCommand("tersa-wrap make", rewriteOpts{goos: runtime.GOOS}); ok {
		t.Error("wrapped twice")
	}
	if out, err := exec.Command(link, "ls", dir).CombinedOutput(); err != nil || string(out) != "tersa\ntersa-wrap\n" {
		t.Errorf("%v %q", err, out)
	}
	for _, args := range [][]string{{}, {"run", "--", "touch", "x"}, {"mcp"}, {"sh", "-c", "id"}, {"wrap", "ls"}} {
		err := exec.Command(link, args...).Run()
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 126 {
			t.Errorf("must refuse %q: %v", args, err)
		}
	}
	if err := unlinkWrapper(); err != nil {
		t.Error(err)
	}
	if fileExists(link) || !fileExists(filepath.Join(dir, "tersa")) {
		t.Error("uninstalling removes only the second name")
	}
}
