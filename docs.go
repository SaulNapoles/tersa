package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Documentation: man, pydoc, go doc, --help. Whoever opens it is looking for
// one thing in it, and in a text with gaps it may be the one that is missing.
// So every heading, function and option stays, and what explains them goes.

var (
	// an option, a declaration or something that is called
	definitionRe = regexp.MustCompile(`^(-{1,2}[\w?]|(func|type|class|def|var|const|package|module)\b|[\w.$<>]+\()`)
	// Python's own, the same in every class. Not __enter__, __iter__ or
	// __call__: they say what can be done with it.
	dunderRe  = regexp.MustCompile(`^__(eq|ne|lt|le|gt|ge|hash|repr|str|format|dict|weakref|new|reduce|reduce_ex|getstate|setstate|getattribute|setattr|delattr|sizeof|dir|module|slots|annotations|abstractmethods|match_args|subclasshook|init_subclass|traceback|cause|context|suppress_context|doc|static_attributes|firstlineno)__\b`)
	columnsRe = regexp.MustCompile(`^\S.{0,60}?\s{2,}(\S)`) // a name and what it is
	marginRe  = regexp.MustCompile(`^[\s|]*`)               // pydoc draws a line next to each class
	spacesRe  = regexp.MustCompile(`\s{2,}`)
	wordRe    = regexp.MustCompile(`[\p{L}\p{N}]`)

	docTools = []string{"man", "pydoc", "pydoc3", "perldoc", "ri", "info"} // with any argument

	// how long a definition can be, and any other line: the arguments of a
	// function are the last thing to cut
	docWidths = [][2]int{{400, 400}, {400, 200}, {400, 120}, {400, 60}, {200, 60}, {120, 60}, {90, 60}, {60, 60}, {40, 40}}
)

type docLine struct {
	depth  int // columns before the text
	text   string
	column int  // where its second column starts, or 0
	first  bool // after an empty line
	last   bool // before an empty line
}

// docOutline returns the definitions of a documentation, and the first line of
// each paragraph if there is room for them.
func docOutline(lines []string, limit int) (string, bool) {
	var all []docLine
	empty := true
	for _, l := range lines {
		margin := marginRe.FindString(l)
		text := l[len(margin):]
		if !wordRe.MatchString(text) {
			if empty = true; len(all) > 0 {
				all[len(all)-1].last = true
			}
			continue
		}
		d := docLine{text: text, first: empty}
		for _, c := range margin {
			if d.depth++; c == '\t' {
				d.depth = (d.depth + 7) / 8 * 8
			}
		}
		if m := columnsRe.FindStringSubmatchIndex(text); m != nil {
			d.column = d.depth + m[2]
		}
		all = append(all, d)
		empty = false
	}
	if len(all) == 0 {
		return "", false
	}
	all[len(all)-1].last = true

	var defs, more []docLine
	const none = 1 << 20
	hidden := none // the depth of what is left out, with what explains it
	called := map[string]bool{}
	for i, d := range all {
		if d.depth > hidden {
			continue
		}
		hidden = none
		if dunderRe.MatchString(d.text) {
			hidden = d.depth
			continue
		}
		next := docLine{}
		if i+1 < len(all) {
			next = all[i+1]
		}
		row := d.column > 0 && (d.column == next.column || i > 0 && d.column == all[i-1].column)
		size := utf8.RuneCountInString(d.text)
		_, args, _ := strings.Cut(d.text, "(")
		again := called[strings.TrimPrefix(args, "self, ")] // __init__ after Class(…)
		called[args] = strings.HasSuffix(args, ")")
		switch {
		case again && strings.HasPrefix(d.text, "__init__("):
			more = append(more, d)
		case row, definitionRe.MatchString(d.text),
			d.depth < next.depth && (d.first || size < 100), // what is below explains it
			d.first && d.last && size < 60:                  // a heading
			defs, more = append(defs, d), append(more, d)
		case d.first, i > 0 && d.depth > all[i-1].depth: // the start of an explanation
			more = append(more, d)
		}
	}
	defs, more = withoutRepeats(defs), withoutRepeats(more)
	if len(defs) < 10 {
		return "", false
	}
	const title = "Outline of the documentation: every heading, function and option, "
	if text := title + "and the first line of each paragraph:" + writeDoc(more, docWidths[0]); len(text) <= limit {
		return text, true
	}
	var depths []int
	for _, d := range defs {
		if i := sort.SearchInts(depths, d.depth); i == len(depths) || depths[i] != d.depth {
			depths = append(depths, 0)
			copy(depths[i+1:], depths[i:])
			depths[i] = d.depth
		}
	}
	for n := len(depths); n > 0; n-- {
		what := title + "without what explains them"
		if n < len(depths) {
			what = "Outline of the documentation, only its first levels"
		}
		var kept []docLine
		for _, d := range defs {
			if d.depth <= depths[n-1] {
				kept = append(kept, d)
			}
		}
		for _, widths := range docWidths {
			text := writeDoc(kept, widths)
			if strings.Contains(text, "…\n") {
				text = " (… is where a line was cut):" + text
			} else {
				text = ":" + text
			}
			if text = what + text; len(text) <= limit {
				return text, len(text) > limit/8 // only a few titles say less than the usual digest
			}
		}
	}
	return "", false
}

// withoutRepeats leaves once the titles that come again and again, such as the
// "Methods defined here:" of every class, and what is below each "Methods
// inherited from X:". Any other function stays: without it, a class would seem
// not to have it.
func withoutRepeats(lines []docLine) (out []docLine) {
	const none = 1 << 20
	times, seen := map[string]int{}, map[string]bool{}
	for _, d := range lines {
		times[d.text]++
	}
	hidden, from, depth := none, "", 0
	for _, d := range lines {
		if d.depth > hidden {
			continue // it explains a function that is left out
		}
		hidden = none
		if d.depth < depth {
			from = ""
		}
		if definitionRe.MatchString(d.text) {
			if id := from + "\n" + d.text; from != "" && seen[id] {
				hidden = d.depth
				continue
			} else {
				seen[id] = true
			}
		} else if d.depth <= depth || from == "" {
			from, depth = "", d.depth
			if strings.Contains(d.text, " inherited from ") {
				from = d.text
			} else if times[d.text] > 2 && seen[d.text] {
				continue
			}
			seen[d.text] = true
		}
		out = append(out, d)
	}
	return out
}

func writeDoc(lines []docLine, widths [2]int) string {
	var b strings.Builder
	var up []int // the depths of what is above
	for _, d := range lines {
		for len(up) > 0 && up[len(up)-1] >= d.depth {
			up = up[:len(up)-1]
		}
		width := widths[1]
		if definitionRe.MatchString(d.text) {
			width = widths[0]
		}
		b.WriteString("\n" + strings.Repeat("  ", len(up)) + cutText(spacesRe.ReplaceAllString(d.text, "  "), width))
		up = append(up, d.depth)
	}
	return b.String()
}

// readsDocs says if a command prints the documentation of something.
func readsDocs(cmd string) bool {
	docs := false
	for _, seg := range segmentRe.Split(cmd, -1) {
		stages := strings.Split(seg, "|")
		name, args := programOf(stages[0])
		switch {
		case name == "" || name == "cd" || name == "export":
			continue
		case contains(docTools, name), contains(args, "--help"):
		case len(args) > 0 && (args[0] == "help" || name == "go" && args[0] == "doc"):
		case pythonRe.MatchString(name) && len(args) > 1 && args[0] == "-m" && args[1] == "pydoc":
		default:
			return false
		}
		for _, s := range stages[1:] {
			if !isReshaper(s) {
				return false
			}
		}
		docs = true
	}
	return docs
}
