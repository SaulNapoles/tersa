package main

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// The PowerShell fallback is used on Windows machines without Git for Windows.
func TestPowerShellFallback(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PowerShell fallback is only used on Windows")
	}
	s := testSession(t)
	s.sh = shellFor("powershell.exe")
	r := s.Run("Write-Output hola; exit 3", "", 30*time.Second, true)
	if r.Exit != 3 || !strings.Contains(string(r.Output), "hola") {
		t.Fatalf("exit %d output %q", r.Exit, r.Output)
	}
	dir := t.TempDir()
	s.Run("Set-Location -LiteralPath '"+dir+"'", "", 30*time.Second, true)
	if got := s.Cwd(); !strings.EqualFold(strings.TrimRight(got, `\`), strings.TrimRight(dir, `\`)) {
		t.Fatalf("cwd not kept: %q want %q", got, dir)
	}
	r = s.Run("Get-Item does-not-exist", "", 30*time.Second, true)
	if r.Exit == 0 {
		t.Fatalf("failing cmdlet should give a non-zero exit, got output %q", r.Output)
	}
}
