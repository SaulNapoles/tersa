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
