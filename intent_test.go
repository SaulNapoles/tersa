package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandIntent(t *testing.T) {
	cases := map[string]Intent{
		"npm test":                          intentNoise,
		"npm install && npm run build":      intentNoise,
		"git log --stat -50":                intentNoise,
		"git diff --stat":                   intentNoise,
		"cat app.log":                       intentNoise,
		"tail -n 500 logs/server.log":       intentNoise,
		"npm test 2>&1 | cat":               intentNoise,
		"cat main.go":                       intentContent,
		"cd src && sed -n '1,200p' hook.go": intentContent,
		"rtk cat main.go":                   intentContent,
		"LC_ALL=C cat main.go":              intentContent,
		"git diff":                          intentContent,
		"git -C repo show HEAD":             intentContent,
		"npm test 2>&1 | tail -50":          intentContent,
		"npm install; cat package.json":     intentContent,
		"grep -rn foo src":                  intentSearch,
		"rg foo":                            intentSearch,
		"git grep foo":                      intentSearch,
		"ps aux | grep node":                intentSearch,
		"cat a.go | grep func | head -20":   intentContent,
		"":                                  intentNoise,
		// filters that only reshape keep the purpose of what they read
		"sed -n 26,135p README.md | cut -c1-900": intentContent,
		"git diff | cat":                         intentContent,
		"find . -name '*.go' | sort":             intentNoise,
		"grep -rn foo src | cut -c1-200":         intentSearch,
		"for f in a b; do cat $f.go; done":       intentContent,
		// a script written for the question prints its answer
		"python3 - <<'E'\nprint(1)\nE":  intentSearch,
		"node -e 'console.log(1)'":      intentSearch,
		"python3 build.py":              intentNoise,
		"curl -s x.dev/a | jq '.items'": intentSearch,
		"jq . big.json":                 intentNoise,
		"npm install --help":            intentSearch,
		"gh pr diff 12":                 intentContent,
	}
	for cmd, want := range cases {
		if got := commandIntent(cmd); got != want {
			t.Errorf("%q: intent %d, want %d", cmd, got, want)
		}
	}
}

func TestHookLeavesSourceCodeAlone(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	src := strings.Repeat("func a() error { return nil }\nvar x = 1\n", 400)
	for _, cmd := range []string{"cat main.go", "sed -n '1,800p' main.go", "git diff"} {
		if _, ok := hookResponse(hookEvent(cmd, src, "", false)); ok {
			t.Errorf("%s: the text Claude asked for was cut", cmd)
		}
	}
}

// Claude Code gives the hook only the first 30,000 chars of a longer output,
// plus the path of the whole one.
func TestHookReadsPersistedOutput(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	full := bigLog() + "src/x.go:12: error: needle\n" + bigLog() + "THE END\n"
	file := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(file, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, ok := hookResponse(persistedEvent("npm test", full[:30000], file))
	if !ok {
		t.Fatal("expected a rewrite")
	}
	up := resp["hookSpecificOutput"].(map[string]any)["updatedToolOutput"].(map[string]any)
	out := up["stdout"].(string)
	for _, want := range []string{"needle", "THE END", fmt.Sprintf("%d→", len(full))} {
		if !strings.Contains(out, want) {
			t.Errorf("lost %q in:\n%s", want, out)
		}
	}
	if _, there := up["persistedOutputPath"]; there {
		t.Error("persistedOutputPath makes Claude Code cut the text to 2 KB")
	}
	// file gone: don't pretend that the first part is everything
	if _, ok := hookResponse(persistedEvent("npm test", full[:30000], file+".gone")); ok {
		t.Error("must not rewrite when the whole output can't be read")
	}
}

func TestClaudeCodeView(t *testing.T) {
	long := strings.Repeat("x", 40000) + "END"
	if v := claudeCodeView(long, 1); strings.Contains(v, "END") || len(v) > 10100 {
		t.Errorf("a long failure loses its end, len %d", len(v))
	}
	if v := claudeCodeView(long, 0); len(v) > 2400 {
		t.Errorf("a long success is a preview, len %d", len(v))
	}
	if v := claudeCodeView("ok", 0); v != "ok" {
		t.Error(v)
	}
}

func TestOtherCompactors(t *testing.T) {
	mk := func(cmd string) []byte {
		return []byte(fmt.Sprintf(`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":%q}]}]}}`, cmd))
	}
	for cmd, want := range map[string]int{
		"rtk hook claude": 1, "/Users/a/.claude/hooks/rtk-rewrite.sh": 1,
		`C:\bin\fastsh.exe hook`: 1, "prettier --write": 0, "/opt/startkit/check": 0,
	} {
		if got := otherCompactors(mk(cmd)); len(got) != want {
			t.Errorf("%s: %v", cmd, got)
		}
	}
}
