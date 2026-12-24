package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type shell struct {
	kind string // "bash", "sh" or "powershell"
	path string
	args []string // arguments before the script
}

var (
	shellOnce sync.Once
	theShell  shell
)

// detectShell picks the shell commands run in: TERSA_SHELL if set, bash on
// macOS/Linux, Git Bash on Windows (the same shell Claude Code uses there),
// and PowerShell on Windows as a last resort.
func detectShell() shell {
	shellOnce.Do(func() { theShell = findShell(runtime.GOOS, os.Getenv, exec.LookPath, fileExists) })
	return theShell
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func shellFor(path string) shell {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	base = strings.ToLower(strings.TrimSuffix(base, ".exe"))
	switch base {
	case "powershell", "pwsh":
		return shell{"powershell", path, []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command"}}
	case "bash":
		return shell{"bash", path, []string{"-c"}}
	}
	return shell{"sh", path, []string{"-c"}}
}

func findShell(goos string, getenv func(string) string, lookPath func(string) (string, error), exists func(string) bool) shell {
	if p := getenv("TERSA_SHELL"); p != "" {
		return shellFor(p)
	}
	if goos != "windows" {
		for _, p := range []string{"/bin/bash", "/usr/bin/bash", "/usr/local/bin/bash"} {
			if exists(p) {
				return shellFor(p)
			}
		}
		if p, err := lookPath("bash"); err == nil {
			return shellFor(p)
		}
		return shellFor("/bin/sh")
	}
	// Windows: Git Bash first.
	var cands []string
	if p := getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" {
		cands = append(cands, p)
	}
	if git, err := lookPath("git"); err == nil {
		root := filepath.Dir(filepath.Dir(git)) // ...\Git\cmd\git.exe -> ...\Git
		cands = append(cands, filepath.Join(root, "bin", "bash.exe"), filepath.Join(root, "usr", "bin", "bash.exe"))
	}
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if d := getenv(env); d != "" {
			cands = append(cands, filepath.Join(d, "Git", "bin", "bash.exe"))
		}
	}
	if d := getenv("LOCALAPPDATA"); d != "" {
		cands = append(cands, filepath.Join(d, "Programs", "Git", "bin", "bash.exe"))
	}
	for _, c := range cands {
		if exists(c) {
			return shellFor(c)
		}
	}
	// bash.exe in System32 is WSL, which runs in another filesystem: skip it.
	if p, err := lookPath("bash"); err == nil && !strings.Contains(strings.ToLower(p), `\windows\system32`) {
		return shellFor(p)
	}
	if p, err := lookPath("pwsh"); err == nil {
		return shellFor(p)
	}
	if p, err := lookPath("powershell"); err == nil {
		return shellFor(p)
	}
	return shellFor("powershell.exe")
}
