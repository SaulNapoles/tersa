package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// wrapName is a second name for this program that can only do what `tersa wrap`
// does. Some agents remember "always allow" by program: with one name, allowing
// the wrapped tests would also allow `tersa run`, which runs anything.
const wrapName = "tersa-wrap"

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// calledAsWrap says if the program was started by its second name.
func calledAsWrap(arg0 string) bool {
	return strings.TrimSuffix(strings.ToLower(filepath.Base(filepath.ToSlash(arg0))), ".exe") == wrapName
}

func sameFile(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// wrapperPath is where the second name goes: next to the tersa of the PATH.
func wrapperPath() string {
	if p, err := exec.LookPath("tersa"); err == nil && sameFile(p, selfPath()) {
		return filepath.Join(filepath.Dir(p), exeName(wrapName))
	}
	return filepath.Join(filepath.Dir(selfPath()), exeName(wrapName))
}

// wrapperCommand is what goes in front of a program to wrap it.
func wrapperCommand() string {
	self := selfPath()
	if p, err := exec.LookPath(wrapName); err == nil && sameFile(p, self) {
		return wrapName
	}
	if p := wrapperPath(); sameFile(p, self) {
		return shellQuote(filepath.ToSlash(p))
	}
	return selfCommand() + " wrap" // nobody ran `tersa install`, or the folder is read-only
}

// linkWrapper creates the second name, or renews it when it is not for this
// program any more.
func linkWrapper() error {
	self, link := selfPath(), wrapperPath()
	if sameFile(link, self) {
		return nil
	}
	if _, err := os.Lstat(link); err == nil {
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" { // symbolic links need special rights there
		return os.Link(self, link)
	}
	target := self
	if near := filepath.Join(filepath.Dir(link), "tersa"); sameFile(near, self) {
		target = "tersa" // keeps working when both are moved
	}
	return os.Symlink(target, link)
}

// unlinkWrapper deletes the second name. Windows refuses while tersa runs,
// because there both names are the same file.
func unlinkWrapper() error {
	if link := wrapperPath(); sameFile(link, selfPath()) {
		return os.Remove(link)
	}
	return nil
}
