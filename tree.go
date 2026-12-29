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

var (
	npmRootRe = regexp.MustCompile(`^(\S+ )?(/|[A-Za-z]:\\)`)
	// an alias, x@npm:y@1.0.0, counts as the package that it brings
	npmEntryRe = regexp.MustCompile(`^(?:(?:@[^\s@/]+/)?[^\s@/]+@npm:)?((?:@[^\s@/]+/)?[^\s@/]+@\d\S*)( .*)?$`)
)

// npmTotals counts the packages of npm ls, since a tree cut by its depth can't
// be counted and its drawing is easy to count wrong. It returns "" when a line
// is not clearly one of npm's.
func npmTotals(lines []string) string {
	root, entries, deduped, unmet := false, 0, 0, 0
	distinct := map[string]bool{}
	for _, l := range lines {
		loc := treeRe.FindStringIndex(l)
		if loc == nil {
			switch {
			case strings.TrimSpace(l) == "" || strings.HasPrefix(l, "npm "):
			case !root && npmRootRe.MatchString(l):
				root = true
			default:
				return ""
			}
			continue
		}
		entry := strings.TrimSpace(l[loc[1]:])
		if strings.HasPrefix(entry, "UNMET ") {
			unmet++
			continue
		}
		m := npmEntryRe.FindStringSubmatch(entry)
		if !root || m == nil {
			return ""
		}
		entries++
		distinct[m[1]] = true
		if strings.HasPrefix(m[2], " deduped") {
			deduped++
		}
	}
	if entries == 0 {
		return ""
	}
	s := fmt.Sprintf("[counted in the whole tree, without the root: %d different packages (name@version), %d installed copies, %d entries with the %d deduped", len(distinct), entries-deduped, entries, deduped)
	if unmet > 0 {
		s += fmt.Sprintf("; %d UNMET apart", unmet)
	}
	return s + "]"
}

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
	totals := npmTotals(lines)
	if totals != "" {
		totals = "\n" + totals
	}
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
		b.WriteString(totals)
		if b.Len() > max {
			break
		}
		best, ok = b.String(), true
	}
	return best, ok
}
