package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Results of a search that don't fit. An agent that doesn't see a match has to
// search again, so all of them stay, with their file and line, and less text.

var (
	oneFileRe = regexp.MustCompile(`^(\d+):(.*)$`)                              // grep -n x file.go
	noLineRe  = regexp.MustCompile(`^((?:[A-Za-z]:)?[^\s:]*[./][^\s:]*):(.*)$`) // grep -r x .
)

type found struct{ line, text string }

type foundIn struct {
	name string
	all  []found
}

// searchDigest shortens the results of grep, rg, git grep… complete means that
// every match is there.
func searchDigest(lines []string, limit int) (text string, complete, ok bool) {
	var files []*foundIn
	byName := map[string]*foundIn{}
	var others []string
	total, last := 0, 0
	for _, l := range lines {
		if l == "" {
			continue
		}
		name, one := "", found{}
		if m := matchRe.FindStringSubmatch(l); m != nil && m[3][0] == ':' {
			name, one = m[1], found{m[2], m[3][1:]}
		} else if m := oneFileRe.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n <= last { // in the order of the file: this is something else, such as the time in a log
				return "", false, false
			}
			last, one = n, found{m[1], m[2]}
		} else if m := noLineRe.FindStringSubmatch(l); m != nil {
			name, one = m[1], found{"", m[2]}
		} else {
			others = append(others, l)
			continue
		}
		f := byName[name]
		if f == nil {
			f = &foundIn{name: name}
			byName[name] = f
			files = append(files, f)
		}
		one.text = strings.TrimSpace(one.text)
		f.all = append(f.all, one)
		total++
	}
	if total < 30 || len(others)*20 > total { // with context, for example
		return "", false, false
	}
	end := ""
	if len(others) > 0 {
		end = "\n" + strings.Join(others, "\n")
	}
	in := ""
	if len(files) > 1 {
		in = fmt.Sprintf(" in %d files", len(files))
	}
	for _, width := range []int{160, 120, 100, 80, 70, 60, 50, 40, 32, 24} {
		var b strings.Builder
		fmt.Fprintf(&b, "All the %d matches%s. The text of each one is cut at %d characters:", total, in, width)
		for _, f := range files {
			f.write(&b, width, len(f.all))
		}
		if b.Len()+len(end) <= limit {
			return b.String() + end, true, true
		}
	}
	// Too many: the agent will have to search for something more precise, and
	// where they are helps with that. In only one file, such as a log, the usual
	// digest is better: the start, the end and the errors.
	if len(files) == 1 {
		return "", false, false
	}
	for _, most := range []int{10, 5, 3, 2, 1, 0} {
		var b strings.Builder
		fmt.Fprintf(&b, "%d matches%s. How many each file has", total, in)
		if most > 0 {
			b.WriteString(", and the first ones")
		}
		b.WriteByte(':')
		for _, f := range files {
			f.write(&b, 80, most)
		}
		if b.Len()+len(end) <= limit/2 {
			return b.String() + end, false, true
		}
	}
	return "", false, false
}

// write shows the first matches of a file, and how many it has if there are more.
func (f *foundIn) write(b *strings.Builder, width, most int) {
	line := func(one found) {
		if one.line != "" {
			b.WriteString(one.line + ":")
		}
		b.WriteString(cutText(one.text, width))
	}
	switch {
	case len(f.all) > most:
		fmt.Fprintf(b, "\n%s (%d)", f.name, len(f.all))
	case len(f.all) == 1 && f.name != "":
		b.WriteString("\n" + f.name + ":")
		line(f.all[0])
		return
	case f.name != "":
		b.WriteString("\n" + f.name)
	}
	for _, one := range f.all[:min(most, len(f.all))] {
		if b.WriteByte('\n'); f.name != "" {
			b.WriteString("  ")
		}
		line(one)
	}
}

// cutText keeps the start of a text, in whole characters.
func cutText(s string, width int) string {
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	n := 0
	for i := range s {
		if n == width-1 {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
