package main

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMistakesLeaveTheOutputAlone(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	raw := strings.Repeat("compiling another file of the project\n", 900)
	event, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_input": map[string]any{"command": "make"},
		"tool_response": map[string]any{"stdout": raw[:29000], "stderr": "", "interrupted": false, "isImage": false}})
	hook := func() string {
		var out bytes.Buffer
		runHook("", bytes.NewReader(event), &out)
		return out.String()
	}
	list := []string{"ls", "bench/corpus/../../bench/corpus"}
	if hook() == "" || Digest([]byte(raw), DigestOptions{MaxChars: 4000}).Text == raw {
		t.Fatal("this output doesn't get shorter")
	}
	want := capture(t, func() { wrapCommand(list) })

	hideMistakes, mistake = true, func() { panic("a mistake") }
	defer func() { hideMistakes, mistake = false, func() {} }()
	if out := hook(); out != "" {
		t.Errorf("the hook says %.200q", out)
	}
	if d := Digest([]byte(raw), DigestOptions{MaxChars: 4000}); d.Text != raw || d.Truncated {
		t.Errorf("a part is missing: %d characters", len(d.Text))
	}
	if !hasCommand("ls") {
		return // Windows without the tools of Git
	}
	code := -1
	if out := capture(t, func() { code = wrapCommand(list) }); out != want || code != 0 {
		t.Errorf("exit code %d, %.200q", code, out)
	}
}

// Real outputs, mixed at random, to look for mistakes that a clean one doesn't
// show: lines out of place, cut in the middle, repeated, stuck together.
func TestMixedOutputs(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	t.Setenv("TERSA_NO_STATS", "1")
	files, _ := filepath.Glob("bench/corpus/*.txt")
	var texts [][]string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, strings.Split(string(data), "\n"))
	}
	texts = append(texts, randomPaths(rand.New(rand.NewSource(3)), 600))
	if len(texts) < 10 {
		t.Fatal("no outputs to mix")
	}
	seed := time.Now().UnixNano()
	r := rand.New(rand.NewSource(seed))
	commands := []string{"npm test", "find . -type f", "grep -rn x .", "ls -la", "make", "git log", "man x", "x --help"}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		var b bytes.Buffer
		for n := r.Intn(4); n >= 0; n-- {
			lines := texts[r.Intn(len(texts))]
			from := r.Intn(len(lines))
			for _, l := range lines[from:min(len(lines), from+1+r.Intn(300))] {
				switch r.Intn(60) {
				case 0:
					l = l[:r.Intn(len(l)+1)] // maybe half a character
				case 1:
					l += "\n" + l
				case 2:
					l = ""
				case 3:
					l = strings.ReplaceAll(l, " ", "/")
				}
				b.WriteString(l)
				if r.Intn(80) > 0 {
					b.WriteByte('\n')
				}
			}
		}
		raw, most := b.Bytes(), []int{0, 1, 30, 300, 1000, 4000, 16000}[r.Intn(7)]
		func() {
			defer func() {
				if e := recover(); e != nil {
					f := filepath.Join(os.TempDir(), "tersa-mistake.txt")
					_ = os.WriteFile(f, raw, 0o600)
					t.Fatalf("seed %d, %d characters at most: %v; the output is in %s", seed, most, e, f)
				}
			}()
			d := digest(raw, DigestOptions{MaxChars: most, ReportChars: 2 * most, Search: r.Intn(4) == 0, Docs: r.Intn(4) == 0})
			if most >= 1000 && len(d.Text) > 2*most+200 {
				t.Errorf("seed %d: %d characters, and the most is %d", seed, len(d.Text), 2*most)
			}
			shrink(result{cmd: commands[r.Intn(len(commands))], stdout: string(raw)})
		}()
	}
}
