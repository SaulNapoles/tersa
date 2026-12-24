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
	emailRe     = regexp.MustCompile(` <[^>]*>$`)
	gitLogDates = "Mon Jan 2 15:04:05 2006 -0700"
)

// gitLogDigest turns a long git log into one line per commit, after the newest
// one as it was. Cutting the middle, as with other outputs, would hide whole
// commits. It gives up when
// the log has patches, a graph or another format.
func gitLogDigest(lines []string) ([]item, bool) {
	if len(lines) == 0 || !commitRe.MatchString(lines[0]) {
		return nil, false
	}
	type commit struct{ hash, refs, author, date, subject, files string }
	var all []commit
	var at []int
	for i, l := range lines {
		if m := commitRe.FindStringSubmatch(l); m != nil {
			all, at = append(all, commit{hash: m[1][:10], refs: m[2]}), append(at, i+1)
			continue
		}
		c := &all[len(all)-1]
		if strings.HasPrefix(l, "diff --git ") || strings.HasPrefix(l, "@@ ") {
			return nil, false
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
			c.files = " · files: " + m[1]
		}
	}
	if len(all) < 5 {
		return nil, false
	}
	var out []item
	for i, l := range lines[:min(at[1]-1, 15)] {
		out = append(out, item{text: shortenLine(l, 300), orig: i + 1})
	}
	out = append(out, item{text: fmt.Sprintf("The other %d commits, one per line (hash, date, author, subject):", len(all)-1), orig: at[1]})
	for i, c := range all {
		if c.author == "" || c.date == "" {
			return nil, false
		}
		if i == 0 {
			continue
		}
		out = append(out, item{text: shortenLine(fmt.Sprintf("%s%s %s %s: %s%s", c.hash, c.refs, c.date, c.author, c.subject, c.files), 300), orig: at[i]})
	}
	return out, true
}
