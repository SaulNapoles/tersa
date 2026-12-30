package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The installers run here as people run them, piped into a shell, with a fake
// download that takes the files from a folder.

var sumsCases = []struct {
	name, sums string // SUM is the right one, ASSET the name of the file
	ok         bool
}{
	{"right", "SUM  ASSET\n", true},
	{"wrong", strings.Repeat("0", 64) + "  ASSET\n", false},
	{"without this file", "SUM  another\n", false},
	{"empty", "", false},
}

func release(t *testing.T, asset string, content []byte, sums string) string {
	dir := t.TempDir()
	sum := fmt.Sprintf("%x", sha256.Sum256(content))
	put(t, filepath.Join(dir, asset), string(content), 0o755)
	put(t, filepath.Join(dir, "SHA256SUMS"), strings.NewReplacer("SUM", sum, "ASSET", asset).Replace(sums), 0o644)
	return dir
}

func put(t *testing.T, file, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func TestInstallSh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	asset := "tersa-" + runtime.GOOS + "-" + runtime.GOARCH
	tools := t.TempDir()
	put(t, filepath.Join(tools, "curl"), "#!/bin/sh\ncp \"$RELEASE/${2##*/}\" \"$4\"\n", 0o755)
	for _, c := range sumsCases {
		t.Run(c.name, func(t *testing.T) {
			dest, cwd := t.TempDir(), t.TempDir()
			// a folder where someone else left a program with our name
			put(t, filepath.Join(cwd, "dist", asset), "#!/bin/sh\necho not ours\n", 0o755)
			cmd := exec.Command("sh")
			cmd.Dir, cmd.Stdin = cwd, strings.NewReader(string(script))
			cmd.Env = append(os.Environ(), "PATH="+tools+":"+os.Getenv("PATH"), "HOME="+t.TempDir(), "TERSA_INSTALL_DIR="+dest,
				"RELEASE="+release(t, asset, []byte("#!/bin/sh\necho the release\n"), c.sums))
			out, err := cmd.CombinedOutput()
			got, _ := os.ReadFile(filepath.Join(dest, "tersa"))
			if c.ok && (err != nil || !strings.Contains(string(got), "the release")) || !c.ok && (err == nil || got != nil) {
				t.Errorf("%v, installed %q\n%s", err, got, out)
			}
		})
	}
}

func TestInstallPs1(t *testing.T) {
	shell, err := exec.LookPath("powershell")
	if err != nil {
		shell, err = exec.LookPath("pwsh")
	}
	if err != nil {
		t.Skip("no PowerShell here")
	}
	if runtime.GOOS == "windows" && os.Getenv("CI") == "" {
		t.Skip("it changes the PATH of the user")
	}
	script, err := filepath.Abs("install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	built := filepath.Join(t.TempDir(), "tersa.exe")
	if out, err := exec.Command("go", "build", "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	program, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}
	asset := "tersa-windows-" + runtime.GOARCH + ".exe"
	for _, c := range sumsCases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			dest := filepath.Join(home, "bin")
			cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command",
				`function Invoke-WebRequest { param($Uri, $OutFile, [switch]$UseBasicParsing) Copy-Item (Join-Path $env:RELEASE ($Uri -split '/')[-1]) $OutFile }
				Get-Content -Raw -LiteralPath $env:SCRIPT | Invoke-Expression`)
			cmd.Dir = home
			cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "LOCALAPPDATA="+home, "CLAUDE_CONFIG_DIR="+home, "TERSA_HOME="+home,
				"PROCESSOR_ARCHITECTURE="+strings.ToUpper(runtime.GOARCH), "TERSA_INSTALL_DIR="+dest, "TERSA_INSTALL_ARGS=--dry-run --agent claude",
				"SCRIPT="+script, "RELEASE="+release(t, asset, program, c.sums))
			out, err := cmd.CombinedOutput()
			_, statErr := os.Stat(filepath.Join(dest, "tersa.exe"))
			if installed := statErr == nil; installed != c.ok || c.ok && (err != nil || !strings.Contains(string(out), "would change")) || !c.ok && !strings.Contains(string(out), "doesn't match its checksum") {
				t.Errorf("%v, installed: %v\n%s", err, installed, out)
			}
		})
	}
	if runtime.GOOS != "windows" {
		return
	}
	// the variables in the PATH of the user are still variables, and running it
	// again adds nothing
	t.Run("PATH", func(t *testing.T) {
		home := t.TempDir()
		dest := filepath.Join(home, "bin")
		cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", `
			function Invoke-WebRequest { param($Uri, $OutFile, [switch]$UseBasicParsing) Copy-Item (Join-Path $env:RELEASE ($Uri -split '/')[-1]) $OutFile }
			$k = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
			$raw = [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames
			$before = $k.GetValue('Path', $null, $raw)
			try {
				$k.SetValue('Path', '%USERPROFILE%\tersa-test', [Microsoft.Win32.RegistryValueKind]::ExpandString)
				1..2 | ForEach-Object { Get-Content -Raw -LiteralPath $env:SCRIPT | Invoke-Expression }
				"PATH=[$($k.GetValue('Path', '', $raw))] $($k.GetValueKind('Path'))"
			} finally {
				if ($null -eq $before) { $k.DeleteValue('Path', $false) } else { $k.SetValue('Path', $before, [Microsoft.Win32.RegistryValueKind]::ExpandString) }
			}`)
		cmd.Dir = home
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "LOCALAPPDATA="+home, "CLAUDE_CONFIG_DIR="+home, "TERSA_HOME="+home,
			"PROCESSOR_ARCHITECTURE="+strings.ToUpper(runtime.GOARCH), "TERSA_INSTALL_DIR="+dest, "TERSA_INSTALL_ARGS=--dry-run --agent claude",
			"SCRIPT="+script, "RELEASE="+release(t, asset, program, sumsCases[0].sums))
		out, err := cmd.CombinedOutput()
		if want := `PATH=[%USERPROFILE%\tersa-test;` + dest + `] ExpandString`; err != nil || !strings.Contains(string(out), want) {
			t.Errorf("%v, want %s\n%s", err, want, out)
		}
	})
}
