package main

import (
	"errors"
	"testing"
)

func TestFindShell(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	look := func(m map[string]string) func(string) (string, error) {
		return func(k string) (string, error) {
			if p, ok := m[k]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		}
	}
	has := func(paths ...string) func(string) bool {
		return func(p string) bool {
			for _, x := range paths {
				if x == p {
					return true
				}
			}
			return false
		}
	}
	// macOS / Linux
	if s := findShell("darwin", env(nil), look(nil), has("/bin/bash")); s.kind != "bash" || s.path != "/bin/bash" {
		t.Errorf("darwin: %+v", s)
	}
	if s := findShell("linux", env(nil), look(nil), has()); s.kind != "sh" {
		t.Errorf("linux without bash: %+v", s)
	}
	if s := findShell("darwin", env(map[string]string{"TERSA_SHELL": "/opt/homebrew/bin/bash"}), look(nil), has()); s.path != "/opt/homebrew/bin/bash" {
		t.Errorf("override: %+v", s)
	}
	// Windows: Git Bash found from git.exe, WSL bash skipped, PowerShell last.
	gitRoot := "C:/Program Files/Git"
	s := findShell("windows", env(nil), look(map[string]string{"git": gitRoot + "/cmd/git.exe", "bash": `C:\Windows\System32\bash.exe`}), func(p string) bool {
		return p == gitRoot+"/bin/bash.exe" || p == `C:\Program Files\Git\bin\bash.exe`
	})
	if s.kind != "bash" {
		t.Errorf("windows with git: %+v", s)
	}
	s = findShell("windows", env(nil), look(map[string]string{"bash": `C:\Windows\System32\bash.exe`, "powershell": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`}), has())
	if s.kind != "powershell" {
		t.Errorf("windows without git must not use WSL bash: %+v", s)
	}
	if s := shellFor(`C:\Program Files\PowerShell\7\pwsh.exe`); s.kind != "powershell" || s.args[len(s.args)-1] != "-Command" {
		t.Errorf("pwsh: %+v", s)
	}
}
