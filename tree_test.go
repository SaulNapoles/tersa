package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestTreeKeepsFirstLevels(t *testing.T) {
	for name, s := range map[string][3]string{
		"npm unicode": {"├─┬ ", "│ ├── ", "│ │ └── "},
		"npm ascii":   {"+-- ", "| +-- ", "| | `-- "},
		"cargo":       {"├── ", "│   ├── ", "│   │   └── "},
	} {
		var b strings.Builder
		b.WriteString("app@1.0.0\n")
		for i := 0; i < 40; i++ {
			fmt.Fprintf(&b, "%stop%c%d@1.%d.0\n", s[0], 'a'+i%26, i, i)
			for j := 0; j < 8; j++ {
				fmt.Fprintf(&b, "%schild-%c@2.0.%d\n%sdeep-%c@3.0.0\n", s[1], 'a'+j, i, s[2], 'a'+j)
			}
		}
		b.WriteString(s[2] + "UNMET DEPENDENCY lost@4.0.0\n")
		d := Digest([]byte(b.String()), DigestOptions{MaxChars: 4000})
		for i := 0; i < 40; i++ {
			if want := fmt.Sprintf("%stop%c%d@1.%d.0", s[0], 'a'+i%26, i, i); !strings.Contains(d.Text, want) {
				t.Fatalf("%s: lost %q\n%s", name, want, d.Text)
			}
		}
		if !strings.Contains(d.Text, "(+16 below)") || !strings.Contains(d.Text, "UNMET DEPENDENCY lost") || d.OutChars > 4000 || !d.Truncated {
			t.Errorf("%s: %d chars\n%s", name, d.OutChars, d.Text)
		}
	}
	if _, ok := treeDigest(strings.Split(strings.Repeat("plain text\n", 100), "\n"), 4000); ok {
		t.Error("not a tree")
	}
}

func TestNpmTotals(t *testing.T) {
	npm := []string{
		"app@1.0.0 /home/ana/app",
		"├─┬ a@1.0.0", "│ ├── b@2.0.0 deduped", "│ └── @x/c@1.0.0-rc.1", "├── b@2.0.0",
		"├─┬ d@1.0.0 overridden", "│ └── b@1.0.0", "├── web@1.0.0 -> ./packages/web",
		"├─┬ e@1.0.0", "│ ├── b-old@npm:b@1.0.0", "│ ├── UNMET OPTIONAL DEPENDENCY f@>=1 <2", "│ └── b@1.0.0", "",
	}
	want := "7 different packages (name@version), 9 installed copies, 10 entries with the 1 deduped; 1 UNMET apart]"
	if got := npmTotals(npm); !strings.HasSuffix(got, want) {
		t.Errorf("got %q", got)
	}
	ascii := strings.NewReplacer("├─┬", "+--", "├──", "+--", "└──", "`--", "│", "|").Replace(strings.Join(npm, "\n"))
	if got := npmTotals(strings.Split(ascii, "\n")); !strings.HasSuffix(got, want) {
		t.Errorf("ascii: got %q", got)
	}
	for name, lines := range map[string][]string{
		"yarn, with ranges":  {"yarn list v1.22.22", "├─ a@1.0.0", "│  └─ b@^2.0.0"},
		"cargo":              {"app v0.1.0 (/home/ana/app)", "├── serde v1.0.0"},
		"tree":               {"/home/ana/app", "├── src", "└── x@2.png"},
		"two trees":          append(append([]string{}, npm...), npm...),
		"link, no version":   {npm[0], "├── a@ -> ./a"},
		"no root":            npm[1:],
		"nothing installed":  {npm[0], "└── (empty)"},
		"text after the end": append(append([]string{}, npm...), "done"),
	} {
		if got := npmTotals(lines); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	// they stay when the tree is cut, within the budget
	long := []string{npm[0]}
	for i := 0; i < 60; i++ {
		long = append(long, fmt.Sprintf("├─┬ p%d@1.0.%d", i, i), "│ ├── x@1.0.0 deduped", fmt.Sprintf("│ └── y%d@1.0.0", i))
	}
	d := Digest([]byte(strings.Join(long, "\n")), DigestOptions{MaxChars: 2600})
	if !d.Truncated || d.OutChars > 2600 || !strings.Contains(d.Text, "121 different packages (name@version), 120 installed copies, 180 entries") {
		t.Errorf("%d chars\n%s", d.OutChars, d.Text)
	}
}
