package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	commitRe    = regexp.MustCompile(`^commit ([0-9a-f]{40})( \(.+\))?$`)
	filesSumRe  = regexp.MustCompile(`^ (\d+) files? changed`)
	logFieldRe  = regexp.MustCompile(`^(Author|AuthorDate|Date|Commit|CommitDate|Merge): +(.+)$`)
	statLineRe  = regexp.MustCompile(`^ \S.* \| +(\d+( [+-]+)?|Bin.*|Unmerged)$|^ (create mode|delete mode|mode change|rename|copy|rewrite) `)
	emailRe     = regexp.MustCompile(` <[^>]*>$`)
	gitLogDates = "Mon Jan 2 15:04:05 2006 -0700"
)

// gitLogDigest turns a long git log into one line per commit, after the newest
// one, which says so if it is cut. Cutting the middle, as with other outputs, would hide whole
// commits. It gives up when the log has patches, names of files, a graph or
// another format, or when another command printed something after it.
func gitLogDigest(lines []string, ran origin) ([]item, bool) {
	if len(lines) == 0 || !commitRe.MatchString(lines[0]) {
		return nil, false
	}
	type commit struct{ hash, refs, author, date, subject, files, sum string }
	var all []commit
	var at []int
	stats := false  // the files of this commit began
	var rest []item // of its message, after the subject
	for i, l := range lines {
		if m := commitRe.FindStringSubmatch(l); m != nil {
			all, at = append(all, commit{hash: m[1][:10], refs: m[2]}), append(at, i+1)
			stats, rest = false, nil
			continue
		}
		c := &all[len(all)-1]
		if l == "" {
			continue
		}
		if c.sum != "" && !statLineRe.MatchString(l) || c.sum != "" && strings.Contains(l, " | ") {
			return nil, false // nothing of a commit comes after its count of files
		}
		if m := logFieldRe.FindStringSubmatch(l); m != nil && c.subject == "" {
			switch m[1] {
			case "Author":
				c.author = emailRe.ReplaceAllString(m[2], "")
			case "Date", "AuthorDate":
				c.date = m[2]
				if t, err := time.Parse(gitLogDates, m[2]); err == nil {
					c.date = t.Format("2006-01-02")
				}
			}
		} else if c.subject == "" && strings.HasPrefix(l, "    ") {
			c.subject = strings.TrimSpace(l)
		} else if m := filesSumRe.FindStringSubmatch(l); m != nil {
			if !stats {
				return nil, false
			}
			c.files, c.sum = " · files: "+m[1], l
		} else if c.date != "" && statLineRe.MatchString(l) {
			// git leaves an empty line before them; `git log; git diff --stat` doesn't
			if stats = stats || lines[i-1] == ""; !stats {
				return nil, false
			}
		} else if c.date == "" || !strings.HasPrefix(l, "    ") {
			return nil, false
		} else {
			rest = append(rest, item{text: shortenLine(l, 300), orig: i + 1})
		}
	}
	if len(all) < 5 {
		return nil, false
	}
	var out []item
	newest := lines[:at[1]-1]
	for len(newest) > 0 && strings.TrimSpace(newest[len(newest)-1]) == "" {
		newest = newest[:len(newest)-1]
	}
	const keep = 15
	for i, l := range newest[:min(len(newest), keep)] {
		out = append(out, item{text: shortenLine(l, 300), orig: i + 1})
	}
	// Without this, Claude asks again for how many files it touched.
	if rest := len(newest) - keep; rest > 0 {
		sum := all[0].sum
		if sum != "" {
			rest--
		}
		if rest > 0 {
			out = append(out, item{text: fmt.Sprintf("··· [%d more lines of this commit omitted] ···", rest), orig: keep + 1})
		}
		if sum != "" {
			out = append(out, item{text: sum, orig: len(newest)})
		}
	}
	out = append(out, item{text: fmt.Sprintf("The other %d commits, one per line (hash, date, author, subject):", len(all)-1), orig: at[1]})
	counted := false // a commit before the last one has its count of files
	for i, c := range all {
		counted = counted || i < len(all)-1 && c.sum != ""
		if c.author == "" || c.date == "" {
			return nil, false
		}
		if i == 0 {
			continue
		}
		out = append(out, item{text: shortenLine(fmt.Sprintf("%s%s %s %s: %s%s", c.hash, c.refs, c.date, c.author, c.subject, c.files), 300), orig: at[i]})
	}
	last := all[len(all)-1]
	if ran.Several && last.sum != "" && !counted {
		return nil, false // `git log; echo; git diff --stat`
	}
	// The next command may indent its lines like a message, as cargo does.
	if ran.Several && last.sum == "" {
		if len(rest) > keep {
			return nil, false
		}
		out = append(out, rest...)
	}
	return out, true
}
