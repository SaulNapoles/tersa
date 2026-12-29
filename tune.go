package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// parseWindow reads a size like 200k, 200000 or 1M.
func parseWindow(s string) (int, error) {
	mult := 1
	t := strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.HasSuffix(t, "k"):
		mult, t = 1000, t[:len(t)-1]
	case strings.HasSuffix(t, "m"):
		mult, t = 1000000, t[:len(t)-1]
	}
	n, err := strconv.Atoi(t)
	if err != nil || n <= 0 || n > 1000000 || n*mult < 100000 || n*mult > 1000000 {
		return 0, fmt.Errorf("invalid window %q: use a size from 100k to 1M, like 200k", s)
	}
	return n * mult, nil
}

// tuneSettings sets autoCompactWindow in settings.json, or removes it when
// window is 0. overrides lists models with a window of their own, which wins.
func tuneSettings(data []byte, window int) (out []byte, overrides []string, err error) {
	root, err := parseOrdered(data)
	if err != nil {
		return nil, nil, fmt.Errorf("could not read settings.json: %v", err)
	}
	if window > 0 {
		_ = root.set("autoCompactWindow", window)
	} else {
		root.del("autoCompactWindow")
	}
	if ms, err := parseOrdered(root.vals["modelSettings"]); err == nil {
		for _, k := range ms.keys {
			var m map[string]any
			if json.Unmarshal(ms.vals[k], &m) == nil && m["autoCompactWindow"] != nil {
				overrides = append(overrides, k)
			}
		}
	}
	return root.bytes(), overrides, nil
}

func tune(window int, dryRun bool) error {
	settings := filepath.Join(claudeDir(), "settings.json")
	data, err := os.ReadFile(settings)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, overrides, err := tuneSettings(data, window)
	if err != nil {
		return err
	}
	what := fmt.Sprintf("autoCompactWindow = %d", window)
	if window == 0 {
		what = "autoCompactWindow removed (Claude Code's default)"
	}
	switch {
	case bytes.Equal(bytes.TrimSpace(out), bytes.TrimSpace(data)):
		fmt.Printf("· %s: nothing to change\n", settings)
	case dryRun:
		fmt.Printf("· would change %s: %s\n", settings, what)
	default:
		if err := writeSettings(settings, data, out); err != nil {
			return err
		}
		fmt.Printf("· %s: %s\nIt applies to new sessions.\n", settings, what)
	}
	for _, m := range overrides {
		fmt.Printf("· note: %s has its own window, which wins; change it with /autocompact in Claude Code\n", m)
	}
	if os.Getenv("CLAUDE_CODE_AUTO_COMPACT_WINDOW") != "" {
		fmt.Println("· note: CLAUDE_CODE_AUTO_COMPACT_WINDOW is set in your environment, and it wins")
	}
	return nil
}

// writeSettings saves the new settings and keeps the previous ones next to them.
func writeSettings(path string, old, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if len(old) > 0 {
		if err := os.WriteFile(path+".tersa.bak", old, 0o600); err != nil {
			return err
		}
		fmt.Printf("· backup: %s.tersa.bak\n", path)
	}
	return replaceFile(path, data)
}

// replaceFile changes a file in one step, so that it is never left half
// written. A link stays a link: it is the file it leads to that changes.
func replaceFile(path string, data []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tersa-*")
	if err != nil { // a folder where only this file can be changed
		return os.WriteFile(path, data, mode)
	}
	defer os.Remove(f.Name()) // nothing to remove once it has its new name
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
