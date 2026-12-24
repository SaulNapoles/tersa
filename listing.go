package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Long lists of files. An agent that doesn't see a name in a list with a gap
// has to look again, which costs more than the names: these keep them all when
// they fit, and otherwise close the biggest folders and say how many they have.

const minListing = 30 // entries

var (
	listedRe = regexp.MustCompile(`^(?:[A-Za-z]:)?[^\s:]+$`)
	spacedRe = regexp.MustCompile(`^(?:[A-Za-z]:)?[^\s:]*/[^:\t]* [^:\t]*$`) // ./my notes.txt
	// permissions, links, owner, group, size (or device numbers), date, name
	lsRe = regexp.MustCompile(`^([bcdlps-])[rwxsStT-]{9}[@+.]?\s+\d+\s+\S+\s+\S+\s+(\d+(?:\.\d+)?[BKMGTP]?|\d+,\s*\d+|0x[0-9a-f]+)\s+(?:[\p{L}\d.]+\s+[\p{L}\d.]+\s+[\d:]+|\d{4}-\d\d-\d\d \d\d:\d\d)\s(.+)$`)
)

// neverRead are folders that stay closed when the list doesn't fit.
var neverRead = map[string]bool{".git/": true, "node_modules/": true, "__pycache__/": true, ".venv/": true, "venv/": true,
	".cache/": true, ".mypy_cache/": true, ".pytest_cache/": true, ".ruff_cache/": true, ".tox/": true, ".gradle/": true, ".next/": true}

// listing shortens a list of paths or the output of `ls -l`. The whole list may
// take up to limit characters, and a summary by folder up to budget.
func listing(lines []string, budget, limit int) (text string, complete, ok bool) {
	if text, complete, ok = longNames(lines, budget, limit); ok {
		return text, complete, true
	}
	what := "paths, by folder"
	if paths, long, ok := severalFolders(lines); ok {
		if lines = paths; long {
			what += ", without sizes or dates"
		}
	}
	return pathList(lines, what, budget, limit)
}

// severalFolders turns `ls -l one two`, `ls -lR` and `ls -R` into paths. Each
// folder starts with its name and a colon. long: they had sizes and dates.
func severalFolders(lines []string) (paths []string, long, ok bool) {
	dir, folders, names := "", 0, []string{}
	seen := map[string]bool{}
	for i, l := range lines {
		if strings.HasSuffix(l, ":") && (i == 0 || lines[i-1] == "") {
			if !byName(names) {
				return nil, false, false
			}
			if dir = strings.TrimPrefix(l[:len(l)-1], "./"); dir != "/" {
				dir = strings.TrimSuffix(dir, "/")
			}
			if folders == 0 && len(paths) > 0 { // macOS doesn't name the first one
				folders++
				for k, name := range paths {
					paths[k] = dir[:strings.LastIndexByte(dir, '/')+1] + name
					seen[paths[k]] = true
				}
			}
			// ls -R only goes into folders that it has listed: something else
			// with titles, such as a report, doesn't
			if long = i+1 < len(lines) && strings.HasPrefix(lines[i+1], "total "); !long && folders > 0 && !seen[dir] {
				return nil, false, false
			}
			if dir == "." {
				dir = ""
			} else if dir != "/" {
				dir += "/"
			}
			folders, names = folders+1, nil
			continue
		}
		if l == "" || strings.HasPrefix(l, "total ") {
			long = long || l != ""
			continue
		}
		name := l
		if long {
			m := lsRe.FindStringSubmatch(l)
			if m == nil {
				return nil, false, false
			}
			if name = strings.TrimLeft(m[3], " "); name == "." || name == ".." {
				continue
			}
			if m[1] == "l" {
				name, _, _ = strings.Cut(name, " -> ")
			}
		}
		names = append(names, name)
		paths = append(paths, dir+name)
		seen[dir+name] = true
	}
	return paths, long, folders > 1 && byName(names)
}

// folder of a list of paths. The ones with too much inside stay closed.
type folder struct {
	path  string // ends in a slash
	files []string
	subs  []*folder
	total int // paths inside, at any depth
	open  bool
	more  int // files of the end that are not shown
}

// pathList groups the paths of find, git ls-files, rg --files, tar t… The text
// says what they are.
func pathList(lines []string, what string, budget, limit int) (text string, complete, ok bool) {
	top := &folder{}
	byPath := map[string]*folder{"": top}
	var find func(path string) *folder
	find = func(path string) *folder {
		f := byPath[path]
		if f == nil {
			f = &folder{path: path}
			byPath[path] = f
			up := find(path[:strings.LastIndexByte(path[:len(path)-1], '/')+1])
			up.subs = append(up.subs, f)
		}
		return f
	}
	var others []string // errors
	sameName := map[string]int{}
	alone, spaced := 0, 0
	for _, l := range lines {
		switch {
		case l == "" || l == ".":
			continue
		case !listedRe.MatchString(l) && (!spacedRe.MatchString(l) || strings.Contains(l, "  ")): // with two, it is a table
			others = append(others, l)
			continue
		case !strings.Contains(l, "/"):
			alone++ // git ls-files gives these for the files of the main folder
		}
		i := strings.LastIndexByte(strings.TrimSuffix(l, "/"), '/') + 1
		f := find(l[:i])
		f.files = append(f.files, l[i:])
		sameName[l[i:]]++
		if strings.Contains(l[i:], " ") {
			spaced++ // some names do, but not most of them
		}
		for {
			f.total++
			if f == top {
				break
			}
			f = byPath[f.path[:strings.LastIndexByte(f.path[:len(f.path)-1], '/')+1]]
		}
	}
	if top.total < minListing || len(others)*20 > top.total || alone*2 > top.total || spaced*3 > top.total {
		return "", false, false
	}
	end := ""
	if len(others) > 0 {
		end = "\n" + strings.Join(others, "\n")
	}
	// A folder that is also in the list as a path is not said twice.
	for _, f := range byPath {
		files := f.files[:0]
		for _, name := range f.files {
			if byPath[f.path+strings.TrimSuffix(name, "/")+"/"] == nil {
				files = append(files, name)
			}
		}
		f.files = files
	}
	root := top
	for len(root.files) == 0 && len(root.subs) == 1 {
		root = root.subs[0]
	}

	if text, ok = oneName(root, sameName); ok && len(text)+len(end) <= limit {
		return text + end, true, true
	}

	size := 0
	for _, f := range byPath {
		f.open = true
		size += len(f.path)
	}
	if size <= limit {
		text = fmt.Sprintf("All the %d %s:%s%s", top.total, what, root.tree(), end)
		if len(text) <= limit {
			return text, true, true
		}
	}

	// Too long: only what fits.
	text = fmt.Sprintf("%d %s. A number after a folder is how many it has inside, not listed here:", top.total, what)
	for _, f := range byPath {
		f.open = false
	}
	left := budget - len(text) - len(end)
	if left < budget/2 {
		return "", false, false
	}
	if !root.openSmall(left) { // not even the names of its folders fit: the first ones
		root.more = 0
		return text + "\n" + someWords(root.words(), left) + end, false, true
	}
	return text + root.tree() + end, false, true
}

// openSmall opens the folders that fit in left characters, the smallest first:
// the big ones are usually those that nobody wants to read. A folder with
// others inside shows them first, and its own names wait for their turn.
func (f *folder) openSmall(left int) bool {
	type step struct {
		*folder
		names bool // the folder is already open: show its names
		size  int
	}
	var next []step
	var cut, big []*folder // open without all their names, and closed
	open := func(f *folder) {
		f.open = true
		left -= len(f.line())
		if f.more > 0 {
			next = append(next, step{f, true, len(f.files)})
		}
		for _, sub := range f.subs {
			if !neverRead[sub.path[len(f.path):]] {
				next = append(next, step{sub, false, sub.total})
			}
		}
	}
	f.more = len(f.files)
	if len(f.line()) > left/2 {
		return false
	}
	spare := min(left/3, f.namesSize()) // for the names of the main folder
	left -= spare
	open(f)
	for len(next) > 0 {
		k := 0
		for i, s := range next {
			if s.size < next[k].size {
				k = i
			}
		}
		s := next[k]
		next = append(next[:k], next[k+1:]...)
		if !s.names {
			if len(s.subs) > 0 {
				s.more = len(s.files)
			}
			free := len(s.asClosed()) + 1 // its place in the folder that has it
			if len(s.line()) <= left+free {
				left += free
				open(s.folder)
			} else if len(s.subs) == 0 {
				big = append(big, s.folder)
			}
			continue
		}
		size := s.namesSize()
		if s.folder == f {
			left, spare = left+spare, 0
		}
		if size > left {
			cut = append(cut, s.folder)
			continue
		}
		left -= size
		s.more = 0
	}
	fill := func(f *folder, room int) {
		for ; f.more > 0; f.more-- {
			size := len(quoted(f.files[len(f.files)-f.more])) + 2
			if size > room {
				break
			}
			room -= size
			left -= size
		}
	}
	for i, f := range cut { // the names that fit, sharing what is left
		fill(f, left/(len(cut)-i))
	}
	for i, f := range big { // and the first ones of a big folder
		if left < 500 {
			break
		}
		f.open, f.more = true, len(f.files)
		left -= len(f.line())
		fill(f, left/min(2, len(big)-i))
	}
	return true
}

func (f *folder) namesSize() int {
	size := 0
	for _, name := range f.files {
		size += len(quoted(name)) + 1
	}
	return size * 103 / 100 // the line breaks
}

// words are what a folder has directly, with the size of its closed folders.
func (f *folder) words() []string {
	path := f.path
	if path == "" {
		path = "./"
	}
	words := []string{path + ":"}
	for _, sub := range f.subs {
		if !sub.open {
			words = append(words, sub.asClosed())
		}
	}
	for _, name := range f.files[:len(f.files)-f.more] {
		words = append(words, quoted(name))
	}
	if f.more > 0 {
		words = append(words, fmt.Sprintf("… and %d more here", f.more))
	}
	return words
}

func (f *folder) asClosed() string {
	return fmt.Sprintf("%s %d", quoted(f.path[strings.LastIndexByte(f.path[:len(f.path)-1], '/')+1:]), f.total)
}

func (f *folder) line() string {
	words := f.words()
	if len(words) == 1 {
		return "" // only open folders, which have their own lines
	}
	return "\n" + wrapWords(words, " ")
}

// quoted: in a list separated by spaces, a name with spaces needs quotes.
func quoted(name string) string {
	if strings.ContainsAny(name, " \t") {
		return `"` + name + `"`
	}
	return name
}

func (f *folder) tree() string {
	var b strings.Builder
	var write func(f *folder)
	write = func(f *folder) {
		b.WriteString(f.line())
		for _, sub := range f.subs {
			if sub.open {
				write(sub)
			}
		}
	}
	write(f)
	return b.String()
}

// oneName is for the same name in many folders, as in find -name package.json:
// it is enough to say it once.
func oneName(root *folder, sameName map[string]int) (string, bool) {
	common := ""
	for name, n := range sameName {
		if n >= minListing && n*10 >= root.total*9 {
			common = name
		}
	}
	if common == "" {
		return "", false
	}
	var in, rest []string
	var walk func(f *folder)
	walk = func(f *folder) {
		for _, name := range f.files {
			if name != common {
				rest = append(rest, quoted(f.path+name))
			} else if f == root {
				in = append(in, ".")
			} else {
				in = append(in, quoted(strings.TrimSuffix(f.path[len(root.path):], "/")))
			}
		}
		for _, sub := range f.subs {
			walk(sub)
		}
	}
	walk(root)
	where := fmt.Sprintf("these %d folders", len(in))
	if root.path != "" {
		where += " of " + root.path
	}
	text := fmt.Sprintf("%s is in %s, and that is the whole list:\n%s", common, where, wrapWords(in, " "))
	if len(rest) > 0 {
		text += "\nother paths: " + strings.Join(rest, " ")
	}
	return text, true
}

// longNames keeps the names of `ls -l`, and the sizes of the files if they fit.
func longNames(lines []string, budget, limit int) (text string, complete, ok bool) {
	var dirs, files, sized, sizes, links, special, all, names []string
	for _, l := range lines {
		if l == "" || strings.HasPrefix(l, "total ") {
			continue
		}
		m := lsRe.FindStringSubmatch(l)
		if m == nil {
			return "", false, false // several folders, errors: something else to tell
		}
		name := strings.TrimLeft(m[3], " ")
		if name == "." || name == ".." {
			continue
		}
		all = append(all, name)
		if m[1] != "l" {
			name = quoted(name)
		}
		switch m[1] {
		case "d":
			dirs = append(dirs, name)
			name += "/"
		case "l":
			links = append(links, name)
			name, _, _ = strings.Cut(name, " -> ")
			name = quoted(name)
		case "-":
			files = append(files, name)
			sized, sizes = append(sized, name+" "+m[2]), append(sizes, m[2])
		default:
			special = append(special, name)
		}
		names = append(names, name)
	}
	if len(all) < minListing || !byName(all) {
		return "", false, false
	}
	write := func(what string, files []string, sep string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "All the %d entries, only %s:", len(all), what)
		for _, part := range []struct {
			title string
			names []string
			sep   string
		}{{"folders", dirs, " "}, {"files", files, sep}, {"links", links, ", "}, {"special files", special, " "}} {
			if len(part.names) > 0 {
				fmt.Fprintf(&b, "\n%s (%d): %s", part.title, len(part.names), wrapWords(part.names, part.sep))
			}
		}
		return b.String()
	}
	if len(files) > 0 {
		what := "their names, and the exact size of the files in bytes"
		if strings.ContainsAny(strings.Join(sizes, ""), "BKMGTP") { // ls -lh
			what = "their names and the size of the files"
		}
		if text = write(what, sized, ", "); len(text) <= limit {
			return text, true, true
		}
	}
	if text = write("their names", files, " "); len(text) <= limit {
		return text, true, true
	}
	text = fmt.Sprintf("%d entries, only the names, with a slash after the folders:\n", len(all))
	return text + someWords(names, budget-len(text)), false, budget > 2*len(text)
}

// someWords are the first and the last ones that fit in size characters.
func someWords(words []string, size int) string {
	left := size*97/100 - 40 // the line breaks and what is in the middle
	from, to := 0, len(words)
	for tail := left / 3; to > from && len(words[to-1]) < tail; {
		to--
		tail -= len(words[to]) + 1
		left -= len(words[to]) + 1
	}
	for from < to && len(words[from]) < left {
		left -= len(words[from]) + 1
		from++
	}
	if from == to {
		return wrapWords(words, " ")
	}
	return fmt.Sprintf("%s\n  … %d more here …\n  %s", wrapWords(words[:from], " "), to-from, wrapWords(words[to:], " "))
}

// byName: the list is in the order of the names. In any other one, as in
// `ls -lt`, the dates or the sizes are what was asked for.
func byName(names []string) bool {
	fold := func(s string) string { // GNU ls ignores case and punctuation
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	plain, folded := 0, 0
	for i := 1; i < len(names); i++ {
		if names[i] < names[i-1] {
			plain++
		}
		if fold(names[i]) < fold(names[i-1]) {
			folded++
		}
	}
	return min(plain, folded)*20 <= len(names)
}

// wrapWords joins words in lines of about 200 characters, so that `tersa show`
// and the agents that count lines can deal with them.
func wrapWords(words []string, sep string) string {
	var b strings.Builder
	width := 0
	for i, w := range words {
		if i > 0 {
			b.WriteString(sep)
			if width += len(sep); width+len(w) > 200 {
				b.WriteString("\n  ")
				width = 2
			}
		}
		b.WriteString(w)
		width += len(w)
	}
	return b.String()
}
