package main

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// prose makes paragraphs of explanations, with their lines at one depth.
func prose(r *rand.Rand, margin string, paragraphs int) (out []string) {
	words := strings.Fields("the value is returned when no error was found in it and an exception may be raised by any other caller of this one")
	for p := 0; p < paragraphs; p++ {
		for l := 2 + r.Intn(4); l > 0; l-- {
			line := "The"
			for len(line) < 60 {
				line += " " + words[r.Intn(len(words))]
			}
			out = append(out, margin+line)
		}
		out = append(out, strings.TrimRight(margin, " "))
	}
	return out
}

func TestDocOutline(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	long := "ArgumentParser(prog=None, usage=None, description=None, epilog=None, parents=[], formatter_class=<class 'argparse.HelpFormatter'>, argument_default=None, add_help=True, exit_on_error=True)"
	for name, c := range map[string]struct {
		make       func(i int) []string // one definition
		n, limit   int
		want       func(i int) string
		title, not string
	}{
		"go doc": {func(i int) []string {
			return append([]string{fmt.Sprintf("func Index%d(s, substr string) int", i)}, prose(r, "    ", 1)...)
		}, 60, 8000, func(i int) string { return fmt.Sprintf("\nfunc Index%d(s, substr string) int\n  The", i) },
			"Outline of the documentation: every heading, function and option, and the first line of each paragraph:\n", ""},
		"pydoc": {func(i int) []string {
			return append([]string{
				fmt.Sprintf("    class Parser%d(builtins.object)", i), "     |  " + long, "     |  ",
				"     |  __eq__(self, value, /)", "     |      Return self==value.", "     |  ",
				strings.Replace("     |  "+long, "ArgumentParser(", "__init__(self, ", 1)}, prose(r, "     |      ", 4)...)
		}, 22, 6000, func(i int) string {
			return fmt.Sprintf("\nclass Parser%d(builtins.object)\n  %s", i, long)
		}, "Outline of the documentation: every heading, function and option, without what explains them:\n", "__"},
		"man": {func(i int) []string {
			return append([]string{fmt.Sprintf("     -%c num, --option-%d=num", 'a'+i%26, i), ""}, prose(r, "             ", 1+i%2)...)
		}, 80, 8000, func(i int) string { return fmt.Sprintf("\n-%c num, --option-%d=num", 'a'+i%26, i) }, "", ""},
		"help": {func(i int) []string {
			name := fmt.Sprintf("command-%d", i)
			return []string{fmt.Sprintf("   %-22s  Does %d things with %s", name, i, long)}
		}, 150, 16000, func(i int) string { return fmt.Sprintf("\ncommand-%d  Does %d things", i, i) },
			"Outline of the documentation: every heading, function and option, without what explains them (… is where a line was cut):\n", ""},
	} {
		var lines []string
		for i := 0; i < c.n; i++ {
			lines = append(lines, c.make(i)...)
		}
		text, ok := docOutline(lines, c.limit)
		if !ok || len(text) > c.limit || !strings.HasPrefix(text, c.title) || c.not != "" && strings.Contains(text, c.not) {
			t.Errorf("%s: ok %v, %d characters:\n%.400s", name, ok, len(text), text)
		}
		at := 0
		for i := 0; i < c.n; i++ {
			k := strings.Index(text[at:], c.want(i))
			if k < 0 {
				t.Errorf("%s: %q is missing or out of order in\n%.600s", name, c.want(i), text)
				break
			}
			at += k + 1
		}
	}
}

// The arguments of a function are what one looks for: they are cut the last.
// The title that every class repeats goes the first.
func TestDocOutlineCuts(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	signature := "    Parser%d(prog=None, usage=None, description=None, epilog=None, formatter_class=<class 'argparse.HelpFormatter'>, prefix_chars='-', exit_on_error=True)"
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, fmt.Sprintf(signature, i), "    Methods defined here:", "        run(self)", "")
		for k := 0; k < 3; k++ {
			lines = append(lines, fmt.Sprintf("        argument-%d-%d  the explanation of an argument, which goes on and on until the end of the line and more", i, k))
		}
		lines = append(append(lines, ""), prose(r, "            ", 2)...)
		lines = append(lines, "        Methods inherited from Base:", "", "        close(self)", "            Close it, whatever it is", "", "    # ------")
	}
	text, ok := docOutline(lines, 12000)
	if !ok || strings.Count(text, "exit_on_error=True)\n") != 30 || !strings.Contains(text, "argument-29-2") || !strings.Contains(text, "…\n") || !strings.Contains(text[:200], "(… is where a line was cut):") {
		t.Errorf("%v, %d characters:\n%.1500s", ok, len(text), text)
	}
	if strings.Count(text, "Methods defined here:") != 1 || strings.Count(text, "run(self)") != 30 {
		t.Errorf("repeated:\n%.900s", text)
	}
	if strings.Count(text, "Methods inherited from Base:") != 30 || strings.Count(text, "close(self)") != 1 || strings.Count(text, "Close it") > 1 {
		t.Errorf("inherited:\n%.900s", text)
	}
}

func TestDocOutlineOfOtherTexts(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	// justified text has two spaces anywhere: they are not columns
	justified := prose(r, "       ", 60)
	for i, l := range justified {
		if w := strings.Fields(l); len(w) > 3 {
			k := 1 + r.Intn(len(w)-2)
			justified[i] = "       " + strings.Join(w[:k], " ") + "  " + strings.Join(w[k:], " ")
		}
	}
	if text, ok := docOutline(justified, 8000); ok && len(text) > 6000 {
		t.Errorf("a text without definitions:\n%.400s", text)
	}
	if text, ok := docOutline(prose(r, "", 100), 8000); ok {
		t.Errorf("only prose:\n%.400s", text)
	}
	// more options than can fit, below a few titles
	var help []string
	for i := 0; i < 2000; i++ {
		if i%100 == 0 {
			help = append(help, "", fmt.Sprintf("GROUP %d:", i), "")
		}
		help = append(help, fmt.Sprintf("  --option-with-a-name-%d  Explained here", i))
	}
	if text, ok := docOutline(help, 16000); ok {
		t.Errorf("only the titles:\n%.400s", text)
	}
	if _, ok := docOutline(nil, 8000); ok {
		t.Error("nothing at all")
	}
}

func TestDocsInTheHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	doc := func(n int) string {
		r, lines := rand.New(rand.NewSource(6)), []string{"NAME", "    thing - an error that failed", ""}
		for i := 0; i < n; i++ {
			lines = append(lines, append([]string{fmt.Sprintf("    --option-%d", i)}, prose(r, "        ", 1)...)...)
		}
		return strings.Join(lines, "\n") + "\n"
	}
	for _, cmd := range []string{"man thing", "MANPAGER=cat man 1 thing | col -bx", "go doc -all thing", "cd x && python3 -m pydoc thing", "thing help more"} {
		out, _, ok := shrink(result{cmd: cmd, stdout: doc(90)})
		if !ok || len(out) > 8200 || !strings.HasPrefix(out, "Outline of the documentation: ") || !strings.Contains(out, "--option-0\n") || !strings.Contains(out, "--option-89\n") || !strings.Contains(out, "omitted lines: `") {
			t.Errorf("%s: ok %v, %d characters\n%.300s", cmd, ok, len(out), out)
		}
		if out, _, ok := shrink(result{cmd: cmd, stdout: doc(42)}); ok { // 11,000 characters
			t.Errorf("%s: a short one became\n%.300s", cmd, out)
		}
	}
	for _, cmd := range []string{"man thing | grep -A3 option", "man thing | head -300", "cat thing.txt", "thing doc"} {
		if out, _, _ := shrink(result{cmd: cmd, stdout: doc(90)}); strings.HasPrefix(out, "Outline") {
			t.Errorf("%s:\n%.300s", cmd, out)
		}
	}
	// a manual writes bold letters twice: without that, this one is short
	if out, _, ok := shrink(result{cmd: "man thing", stdout: strings.NewReplacer("a", "a\ba", "e", "e\be", "o", "o\bo").Replace(doc(42))}); !ok || out != strings.TrimSpace(doc(42)) {
		t.Errorf("bold: %v\n%.300s", ok, out)
	}
	// --help has the budget of a search
	if out, _, ok := shrink(result{cmd: "thing --help", stdout: doc(60)}); ok {
		t.Errorf("--help that fits:\n%.300s", out)
	}
	if out, _, ok := shrink(result{cmd: "thing --help", stdout: doc(200)}); !ok || !strings.HasPrefix(out, "Outline") {
		t.Errorf("long --help: %v\n%.300s", ok, out)
	}
}
