package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// A line of npm ls, cargo tree, pnpm list, gradle dependencies or tree.
var (
	treeRe    = regexp.MustCompile("^((?:[|│]?[ \u00a0]+)*)(?:[├└][─┬]+|[+`\\\\]-{2,3}) ?")
	treeBadRe = regexp.MustCompile(`(?i)\b(unmet|missing|invalid|extraneous|conflict)\b`)
)

// treeDigest shortens a tree by its depth: the first levels stay complete and
// deeper ones become a count. The start and the end of a tree say little.
func treeDigest(lines []string, max int) (string, bool) {
	depth := make([]int, len(lines)) // column of the branch, -1 for other lines
	columns := map[int]bool{}
	n := 0
	for i, l := range lines {
		depth[i] = -1
		if m := treeRe.FindStringSubmatch(l); m != nil {
			depth[i] = utf8.RuneCountInString(m[1])
			columns[depth[i]] = true
			n++
		}
	}
	if n < 20 || n*10 < len(lines)*8 {
		return "", false
	}
	var levels []int
	for c := range columns {
		levels = append(levels, c)
	}
	sort.Ints(levels)
	best, ok := "", false
	for _, limit := range levels {
		var b strings.Builder
		hidden := 0
		flush := func() {
			if hidden > 0 {
				fmt.Fprintf(&b, "  (+%d below)", hidden)
			}
			hidden = 0
		}
		for i, l := range lines {
			if depth[i] > limit && !isImportant(l) && !treeBadRe.MatchString(l) {
				hidden++
				continue
			}
			flush()
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(l)
		}
		flush()
		if b.Len() > max {
			break
		}
		best, ok = b.String(), true
	}
	return best, ok
}
