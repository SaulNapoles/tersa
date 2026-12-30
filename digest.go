package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// DigestOptions controls how output is compacted.
type DigestOptions struct {
	MaxChars    int  // budget for the returned text (0 = no limit, only cleanup)
	ReportChars int  // budget for a report of failed tests, if it is larger
	Search      bool // the output is what grep, rg… found
	Docs        bool // the output is the documentation of something
	Skip        int  // lines before this text in the saved copy, for the marks
	Ran         origin
}

// DigestResult is the compacted text plus some stats.
type DigestResult struct {
	Text      string
	OrigChars int
	OutChars  int
	OrigLines int
	Truncated bool // lines were omitted (not just cleaned up)
	Report    bool // it is a complete report of the tests that failed
	Known     bool // it is the report of some tests or of a compiler, complete or not
}

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>78DEHMNOZc]`)
	// lines worth keeping when we have to cut
	importantRe = regexp.MustCompile(strings.Join([]string{
		`\b[A-Z]\w*(Error|Exception)\b`,                         // TypeError, AssertionError, NullPointerException
		`(?i:\b(error|fatal|panic|warning|warn)(\[[\w-]+\])?:)`, // error: / error[E0308]: / warning:
		`(?i:\b(error|warning) [A-Z]+\d+\b)`,                    // error TS2304 / error CS1002
		`^\s+\d+:\d+\s+error\s|^npm error `,                     // ESLint, npm
		`\b(ERROR|FATAL|PANIC|WARN|WARNING|FAIL|FAILED|FAILURE)\b`,
		`✗|✖|❌|\bERR!`,
		`(?i:traceback|\bpanic(ked)?\b|segmentation fault|core dumped)`,
		`(?i:\d+ (failed|failing|failures?|errors?)\b)`,
		`(?i:exit (code|status) [1-9])`,
		`(?i:no such file|permission denied|command not found|not recognized as)`,
		`^\s*at .+[:(]\d+`,        // JS/Java stack frames
		`^\s*File ".+", line \d+`, // Python stack frames
		`\.(go|py|js|mjs|cjs|ts|tsx|jsx|swift|rs|java|kt|c|cc|cpp|h|m|rb|php|cs|vue|svelte|astro|scala|dart|exs?|erl|zig|lua|sh|sql|tf|ya?ml):(line )?\d+`,
		`^\s*(Failed \S.*\[|not ok \d|\(fail\) )|\*\*\*[A-Z]`, // dotnet test, TAP, bun, CTest
		`(?i:undefined (reference|symbol))|^CONFLICT \(`,      // linkers, git merge
		`^E\s{2,}`,                     // pytest assertion detail
		`(?i:threshold\b.* not met\b)`, // Jest, when the coverage is too low
	}, "|"))
	// a line that reports success is never "important", even if the test name says error
	passRe = regexp.MustCompile(`^\s*(✔|✓|√|ok\s|PASS\b|--- PASS|=== (RUN|PAUSE|CONT)|.*\bPASSED\b|test .* \.\.\. (ok|ignored)$|Passed \S+ \[)`)
	numRe  = regexp.MustCompile(`0x[0-9a-fA-F]+|[0-9a-fA-F]{7,}|\d+(\.\d+)*`)
)

// clean normalizes raw terminal output: valid UTF-8, no ANSI codes,
// carriage-return progress bars collapsed, trailing spaces trimmed.
func clean(raw []byte) []string {
	if !utf8.Valid(raw) {
		raw = bytes.ToValidUTF8(raw, []byte("�"))
	}
	s := ansiRe.ReplaceAllString(string(raw), "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if i := strings.LastIndexByte(l, '\r'); i >= 0 {
			// a progress bar redraws the line: keep the last non-empty state
			parts := strings.Split(l, "\r")
			l = ""
			for j := len(parts) - 1; j >= 0; j-- {
				if strings.TrimSpace(parts[j]) != "" {
					l = parts[j]
					break
				}
			}
		}
		for strings.Contains(l, "\b") {
			i := strings.IndexByte(l, '\b')
			if i > 0 {
				l = l[:i-1] + l[i+1:]
			} else {
				l = l[i+1:]
			}
		}
		out = append(out, strings.TrimRight(l, " \t"))
	}
	// drop trailing empty lines
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// item is a line of output after folding; orig is its 1-based line number
// in the cleaned output, so markers can point back to the stored copy.
type item struct {
	text string
	orig int
	src  string // what says if the line is important; "" when it can't be
	imp  bool   // set when it is time to choose lines
}

// fold collapses blank runs, exact repeats and runs of near-identical lines
// (same text once numbers and hashes are masked), e.g. progress or download logs.
// compact also groups grep matches by file and paths by folder, which loses
// nothing; lossy drops the middle of runs that differ only in numbers or that
// only report success.
func fold(lines []string, compact, lossy bool) []item { return foldAfter(0, lines, compact, lossy) }

// foldAfter is fold for lines that have others before them in the saved copy.
func foldAfter(skip int, lines []string, compact, lossy bool) []item {
	var out []item
	n := len(lines)
	for i := 0; i < n; {
		l := lines[i]
		if strings.TrimSpace(l) == "" {
			j := i
			for j < n && strings.TrimSpace(lines[j]) == "" {
				j++
			}
			out = append(out, item{text: "", orig: i + 1})
			i = j
			continue
		}
		// exact repeats
		j := i + 1
		for j < n && lines[j] == l {
			j++
		}
		if j-i >= 3 {
			out = append(out, item{text: fmt.Sprintf("%s  [×%d]", l, j-i), orig: i + 1, src: l})
			i = j
			continue
		}
		if compact {
			if g, next := groupRun(lines, i); next > i {
				out = append(out, g...)
				i = next
				continue
			}
		}
		if lossy {
			if j := passRun(lines, i); j-i >= 5 {
				out = append(out,
					item{text: l, orig: i + 1},
					item{text: fmt.Sprintf("  … %d more lines that report success (lines %d-%d) …", j-i-2, skip+i+2, skip+j-1), orig: i + 2},
					item{text: lines[j-1], orig: j})
				i = j
				continue
			}
		}
		// near-identical run
		tpl := numRe.ReplaceAllString(l, "#")
		if lossy && tpl != l && !isImportant(l) {
			k := i + 1
			for k < n && lines[k] != "" && numRe.ReplaceAllString(lines[k], "#") == tpl {
				k++
			}
			if k-i >= 5 {
				out = append(out,
					item{text: lines[i], orig: i + 1},
					item{text: fmt.Sprintf("  … %d similar lines, only numbers differ (lines %d-%d) …", k-i-2, skip+i+2, skip+k-1), orig: i + 2},
					item{text: lines[k-1], orig: k})
				i = k
				continue
			}
		}
		out = append(out, item{text: l, orig: i + 1, src: l})
		i++
	}
	return out
}

func isImportant(l string) bool {
	return mayBeImportant(l) && importantRe.MatchString(l) && !passRe.MatchString(l)
}

// mayBeImportant is a quick look for something that importantRe could match:
// long outputs have many lines and the regexp is slow.
func mayBeImportant(l string) bool {
	if strings.HasPrefix(l, "E  ") {
		return true
	}
	for i := 0; i+1 < len(l); i++ {
		switch c := l[i]; c {
		case ':', '(':
			if d := l[i+1]; d >= '0' && d <= '9' || strings.HasPrefix(l[i:], ":line ") {
				return true
			}
		case '*':
			if l[i+1] == '*' {
				return true
			}
		case 0xE2: // ✗ ✖ ❌
			if s := l[i:]; strings.HasPrefix(s, "✗") || strings.HasPrefix(s, "✖") || strings.HasPrefix(s, "❌") {
				return true
			}
		default:
			for _, w := range importantStarts[c|0x20] {
				if len(l)-i >= len(w) && strings.EqualFold(l[i:i+len(w)], w) {
					return true
				}
			}
		}
	}
	return false
}

// importantStarts has the start of every word in importantRe, by first letter.
var importantStarts = [256][]string{
	'e': {"err", "exception", "exit "}, 'f': {"fatal", "fail", `file "`}, 'p': {"panic", "permission denied"}, 'w': {"warn"},
	't': {"traceback", "threshold"}, 's': {"segmentation"}, 'c': {"core dumped", "command not found", "conflict ("}, 'n': {"no such file", "not recognized", "not ok "}, 'u': {"undefined "},
}

func joinItems(items []item) string {
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(it.text)
	}
	return b.String()
}

// shortenLine cuts very long lines (minified JSON, base64…) keeping both ends.
func shortenLine(s string, max int) string {
	if len(s) <= max {
		return s
	}
	head := max * 3 / 4
	tail := max - head
	// keep rune boundaries
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	t := len(s) - tail
	for t < len(s) && !utf8.RuneStart(s[t]) {
		t++
	}
	return fmt.Sprintf("%s …[+%d chars]… %s", s[:head], t-head, s[t:])
}

// Digest compacts command output to fit opts.MaxChars while keeping the
// beginning, the end and every line that looks like an error or a file:line.
func Digest(raw []byte, opts DigestOptions) (res DigestResult) {
	if !safely(func() { res = digest(raw, opts) }) {
		return DigestResult{Text: string(raw), OrigChars: len(raw), OutChars: len(raw), OrigLines: bytes.Count(raw, []byte("\n")) + 1}
	}
	return res
}

func digest(raw []byte, opts DigestOptions) DigestResult {
	mistake()
	res := DigestResult{OrigChars: len(raw)}
	if len(bytes.TrimSpace(raw)) == 0 {
		return res
	}
	if opts.MaxChars > 0 && len(raw) > opts.MaxChars {
		if js, ok := jsonSkeleton(raw, opts.MaxChars); ok {
			res.Text, res.OutChars, res.Truncated = js, len(js), true
			res.OrigLines = bytes.Count(raw, []byte("\n")) + 1
			return res
		}
	}
	lines := clean(raw)
	res.OrigLines = len(lines)
	items := fold(lines, false, false)
	text := joinItems(items)
	if opts.MaxChars <= 0 || len(text) <= opts.MaxChars {
		res.Text, res.OutChars = text, len(text)
		return res
	}
	if opts.Docs {
		if t, ok := docOutline(lines, opts.MaxChars); ok {
			res.Text, res.OutChars, res.Truncated = t, len(t), true
			return res
		}
	}
	// Over budget. A report says it all; what a search finds can look like one…
	if !opts.Search && !opts.Docs {
		if done, ok := reportDigest(lines, opts); ok {
			done.OrigChars, done.OrigLines, done.Known = res.OrigChars, res.OrigLines, true
			return done
		}
	}
	// …otherwise, first what loses nothing (group by file or folder)…
	items = fold(lines, true, false)
	if text = joinItems(items); len(text) <= opts.MaxChars {
		res.Text, res.OutChars, res.Truncated = text, len(text), true
		return res
	}
	if opts.Search {
		if t, complete, ok := searchDigest(lines, opts.MaxChars); ok {
			res.Text, res.OutChars, res.Truncated, res.Report = t, len(t), true, complete
			return res
		}
	}
	if t, complete, ok := listing(lines, opts.MaxChars, max(opts.MaxChars, opts.ReportChars)); ok {
		res.Text, res.OutChars, res.Truncated, res.Report = t, len(t), true, complete
		return res
	}
	if t, ok := treeDigest(lines, opts.MaxChars); ok {
		res.Text, res.OutChars, res.Truncated = t, len(t), true
		return res
	}
	// …then runs of lines that differ only in numbers or only report success.
	items = foldAfter(opts.Skip, lines, true, true)
	text = joinItems(items)
	if len(text) <= opts.MaxChars {
		res.Text, res.OutChars, res.Truncated = text, len(text), true
		return res
	}
	// Over budget: long lines first.
	lineMax := 400
	for i := range items {
		items[i].text = shortenLine(items[i].text, lineMax)
	}
	text = joinItems(items)
	if len(text) <= opts.MaxChars {
		res.Text, res.OutChars, res.Truncated = text, len(text), true
		return res
	}
	best := fit(items, opts.MaxChars, opts.Skip)
	res.Text = best
	res.OutChars = len(res.Text)
	res.Truncated = true
	return res
}

// reportDigest looks for something with a form of its own: the report of the
// tests that failed, the errors of a compiler or a git log.
func reportDigest(lines []string, opts DigestOptions) (res DigestResult, ok bool) {
	if report, failed, ok := testReport(lines, opts.Ran); ok {
		for i := range report {
			report[i].text = shortenLine(report[i].text, 400)
		}
		limit := max(opts.MaxChars, opts.ReportChars)
		text := joinItems(report)
		res.Report = len(text) <= limit
		if !res.Report && failed {
			if grouped, ok := groupFailures(report, limit); ok {
				text = grouped
			} else { // keep at least the name of every test
				report[0].text = "Report of the failed tests, shortened:"
				for i := range report {
					report[i].imp = failedNameRe.MatchString(report[i].text)
				}
				text = fit(report, limit, opts.Skip)
			}
		}
		if res.Report || failed {
			res.Text, res.OutChars, res.Truncated = text, len(text), true
			return res, true
		}
	}
	if problems, complete, ok := problemReport(lines, max(opts.MaxChars, opts.ReportChars)); ok {
		res.Text, res.OutChars, res.Truncated, res.Report = problems, len(problems), true, complete
		return res, true
	}
	if commits, ok := gitLogDigest(lines, opts.Ran); ok {
		text := joinItems(commits)
		if res.Report = len(text) <= opts.MaxChars; !res.Report {
			text = fit(commits, opts.MaxChars, opts.Skip)
		}
		res.Text, res.OutChars, res.Truncated = text, len(text), true
		return res, true
	}
	return res, false
}

// fit selects lines so that the text stays under limit. Gap markers cost
// characters too, so it looks for the largest line budget that still fits.
func fit(items []item, limit, skip int) string {
	for i := range items {
		items[i].imp = items[i].imp || isImportant(items[i].src)
	}
	best := ""
	lo, hi := 200, limit
	for tries := 0; tries < 12 && lo <= hi; tries++ {
		mid := (lo + hi) / 2
		if t := selectLines(items, DigestOptions{MaxChars: mid, Skip: skip}); len(t) <= limit {
			best, lo = t, mid+1
		} else {
			hi = mid - 1
		}
	}
	if best == "" {
		best = selectLines(items, DigestOptions{MaxChars: 200, Skip: skip})
	}
	return best
}

// selectLines picks head, tail and important lines (with a little context)
// within budget, marking every gap with the line range that was skipped.
func selectLines(items []item, opts DigestOptions) string {
	budget := opts.MaxChars
	n := len(items)
	keep := make([]bool, n)
	used := 0
	markerCost := 40
	add := func(i int) bool {
		if keep[i] {
			return true
		}
		c := len(items[i].text) + 1
		if used+c+markerCost > budget {
			return false
		}
		keep[i] = true
		used += c
		return true
	}
	// 1. head (~20%)
	for i := 0; i < n && used < budget/5; i++ {
		if !add(i) {
			break
		}
	}
	// 2. tail (~30%): summaries and final errors live here
	tailStart := n
	tailBudget := used + budget*3/10
	for i := n - 1; i >= 0 && used < tailBudget; i-- {
		if !add(i) {
			break
		}
		tailStart = i
	}
	_ = tailStart
	// 3. important lines with context, in order of appearance
	type cand struct{ i, prio int }
	var cands []cand
	for i, it := range items {
		if it.imp && !keep[i] {
			cands = append(cands, cand{i, 0})
		}
	}
	for _, c := range cands {
		if !add(c.i) {
			break
		}
	}
	// context around important lines, closest first
	for d := 1; d <= 2; d++ {
		for _, c := range cands {
			if !keep[c.i] {
				continue
			}
			for _, j := range []int{c.i - d, c.i + d} {
				if j >= 0 && j < n {
					add(j)
				}
			}
		}
	}
	// 4. leftover budget: grow head
	for i := 0; i < n; i++ {
		if !keep[i] && !add(i) {
			break
		}
	}
	// a marker costs ~60 chars: fill gaps of 1-2 short lines instead
	for i := 0; i < n; {
		if keep[i] {
			i++
			continue
		}
		j := i
		size := 0
		for j < n && !keep[j] {
			size += len(items[j].text) + 1
			j++
		}
		if j-i <= 2 && size <= 120 && i > 0 && j < n {
			for k := i; k < j; k++ {
				keep[k] = true
			}
		}
		i = j
	}
	// render with gap markers
	var b strings.Builder
	first := true
	for i := 0; i < n; {
		if keep[i] {
			if !first {
				b.WriteByte('\n')
			}
			b.WriteString(items[i].text)
			first = false
			i++
			continue
		}
		j := i
		for j < n && !keep[j] {
			j++
		}
		from := items[i].orig
		to := lastOrig(items, j)
		if !first {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "··· [lines %d-%d omitted] ···", opts.Skip+from, opts.Skip+to)
		first = false
		i = j
	}
	return b.String()
}

func lastOrig(items []item, j int) int {
	if j < len(items) {
		return items[j].orig - 1
	}
	return items[len(items)-1].orig
}

// jsonSkeleton summarizes a large JSON document as its shape: keys, types,
// array lengths and short sample values. Returns ok=false if not JSON.
func jsonSkeleton(raw []byte, max int) (string, bool) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || (t[0] != '{' && t[0] != '[') {
		return "", false
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(t))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil || dec.More() {
		return "", false
	}
	var b strings.Builder
	b.WriteString("JSON summary (shape, sizes and samples):\n")
	writeSkel(&b, v, "", 0, max)
	s := b.String()
	if len(s) > max {
		s = s[:max] + "\n…"
	}
	return s, true
}

func writeSkel(b *strings.Builder, v any, indent string, depth int, max int) {
	if b.Len() > max {
		return
	}
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if depth > 4 {
			fmt.Fprintf(b, "%s{…%d keys}\n", indent, len(keys))
			return
		}
		for _, k := range keys {
			if b.Len() > max {
				return
			}
			switch c := x[k].(type) {
			case map[string]any, []any:
				fmt.Fprintf(b, "%s%s: %s\n", indent, k, kind(c))
				writeSkel(b, c, indent+"  ", depth+1, max)
			default:
				fmt.Fprintf(b, "%s%s: %s\n", indent, k, scalar(c))
			}
		}
	case []any:
		if len(x) == 0 || depth > 4 {
			return
		}
		fmt.Fprintf(b, "%s[0]: %s\n", indent, kind(x[0]))
		switch x[0].(type) {
		case map[string]any, []any:
			writeSkel(b, x[0], indent+"  ", depth+1, max)
		default:
			fmt.Fprintf(b, "%s  e.g. %s\n", indent, scalar(x[0]))
		}
	}
}

func kind(v any) string {
	switch x := v.(type) {
	case map[string]any:
		return fmt.Sprintf("object (%d keys)", len(x))
	case []any:
		return fmt.Sprintf("list (%d items)", len(x))
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	case nil:
		return "null"
	}
	return "?"
}

func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return fmt.Sprintf("%q", shortenLine(x, 80))
	case nil:
		return "null"
	}
	return fmt.Sprint(v)
}
