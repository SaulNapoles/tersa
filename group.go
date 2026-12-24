package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	matchRe      = regexp.MustCompile(`^((?:[A-Za-z]:)?[^\s:]*[./][^\s:]*):(\d+)([:-].*)$`)
	matchParenRe = regexp.MustCompile(`^((?:[A-Za-z]:)?[^\s:()]*[./][^\s:()]*)\((\d+(?:,\d+)?)\)(: .*)$`) // tsc
	pathRe       = regexp.MustCompile(`^(?:[A-Za-z]:)?[^\s:]*/[^\s:/]+$`)
)

// groupRun rewrites a run of lines that share a prefix without losing any of
// them: grep matches in the same file, or paths in the same folder. It
// returns the items and the index of the first line after the run.
func groupRun(lines []string, i int) ([]item, int) {
	re := matchRe
	m := re.FindStringSubmatch(lines[i])
	if m == nil {
		re = matchParenRe
		m = re.FindStringSubmatch(lines[i])
	}
	if m != nil {
		var out []item
		j := i
		for ; j < len(lines); j++ {
			k := re.FindStringSubmatch(lines[j])
			if k == nil || k[1] != m[1] {
				break
			}
			text := "  " + k[2] + k[3]
			if j == i {
				text = m[1] + "\n" + text
			}
			out = append(out, item{text: text, orig: j + 1, src: k[3]})
		}
		if j-i >= 3 {
			return out, j
		}
		return nil, i
	}
	if !pathRe.MatchString(lines[i]) {
		return nil, i
	}
	dir := lines[i][:strings.LastIndexByte(lines[i], '/')+1]
	j := i
	for j < len(lines) && strings.HasPrefix(lines[j], dir) && pathRe.MatchString(lines[j]) &&
		!strings.Contains(lines[j][len(dir):], "/") {
		j++
	}
	if j-i < 3 {
		return nil, i
	}
	var out []item
	cur := item{text: fmt.Sprintf("%s (%d):", dir, j-i), orig: i + 1}
	for k := i; k < j; k++ {
		name := lines[k][len(dir):]
		if len(cur.text)+len(name) > 200 && k > i {
			out = append(out, cur)
			cur = item{text: " ", orig: k + 1}
		}
		cur.text += " " + name
	}
	return append(out, cur), j
}

// passRun measures a run of lines that only report success, such as passing
// tests. It returns the index of the first line after the run.
func passRun(lines []string, i int) int {
	j := i
	for j < len(lines) && passRe.MatchString(lines[j]) {
		j++
	}
	return j
}
