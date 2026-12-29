package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// unlist reads a list by folder back: the paths that it names, and how many it
// says that are in folders left closed.
func unlist(t *testing.T, text string) (paths []string, closed, more int) {
	t.Helper()
	text = strings.ReplaceAll(text, "\n  ", " ")
	wordRe := regexp.MustCompile(`"[^"]*"/?|[^ ]+`)
	moreRe := regexp.MustCompile(` ?… and (\d+) more here$`)
	for _, l := range strings.Split(text, "\n")[1:] {
		dir, names, ok := strings.Cut(l, ": ")
		if !ok {
			t.Fatalf("not a folder: %q", l)
		}
		if m := moreRe.FindStringSubmatch(names); m != nil {
			names = strings.TrimSuffix(names, m[0])
			n, _ := strconv.Atoi(m[1])
			more += n
		}
		words := wordRe.FindAllString(strings.TrimSpace(names), -1)
		for i := 0; i < len(words); i++ {
			w := strings.Trim(words[i], `"`)
			if i+1 < len(words) && strings.HasSuffix(w, "/") {
				if n, err := strconv.Atoi(words[i+1]); err == nil {
					closed += n
					i++
					continue
				}
			}
			paths = append(paths, dir+w)
		}
	}
	return paths, closed, more
}

func randomPaths(r *rand.Rand, files int) []string {
	folders := []string{"./"}
	seen := map[string]bool{}
	var out []string
	for len(out) < files {
		dir := folders[r.Intn(len(folders))]
		if r.Intn(6) == 0 {
			name := fmt.Sprintf("dir%d/", r.Intn(1000))
			if r.Intn(15) == 0 {
				name = "my " + name
			}
			dir += name
			folders = append(folders, dir)
		}
		p := dir + []string{"a", "main", "test_x", "índice", "a file"}[r.Intn(5)] + fmt.Sprint(r.Intn(500)) + []string{".go", ".js", ""}[r.Intn(3)]
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func TestPathListKeepsAll(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	whole, cut := 0, 0
	for i := 0; i < 300; i++ {
		paths := randomPaths(r, 30+r.Intn(400))
		budget := 1000 + r.Intn(2500)
		text, complete, ok := pathList(paths, "paths, by folder", budget, 2*budget)
		if !ok {
			if n := strings.Count(strings.Join(paths, "\n"), "a file"); n*3 <= len(paths) {
				t.Fatalf("%d paths, %d with a space, in %d characters: nothing", len(paths), n, budget)
			}
			continue
		}
		got, closed, more := unlist(t, text)
		if !complete {
			cut++
			if len(text) > budget {
				t.Fatalf("%d characters, and the most is %d:\n%s", len(text), budget, text)
			}
			if len(got)+closed+more != len(paths) {
				t.Fatalf("%d names, %d in closed folders and %d more, of %d:\n%s", len(got), closed, more, len(paths), text)
			}
			all := map[string]bool{}
			for _, p := range paths {
				all[p] = true
			}
			for _, p := range got {
				if !all[p] {
					t.Fatalf("%q is not in the list:\n%s", p, text)
				}
			}
			continue
		}
		whole++
		sort.Strings(got)
		sort.Strings(paths)
		if a, b := strings.Join(got, "\n"), strings.Join(paths, "\n"); a != b || closed != 0 {
			t.Fatalf("read back:\n%s\n\nwas:\n%s", a, b)
		}
	}
	if whole < 50 || cut < 50 {
		t.Errorf("%d whole and %d cut: too few of one kind", whole, cut)
	}
}

func TestPathListOfAProject(t *testing.T) {
	var lines []string
	add := func(format string, n int) {
		for i := 0; i < n; i++ {
			lines = append(lines, fmt.Sprintf(format, i))
		}
	}
	lines = append(lines, ".", "./README.md", "./lib", "./lib/app.js", "./lib/view.js", "./my docs", "./my docs/read me.txt")
	add("./node_modules/pkg%d/index.js", 4000)
	add("./.git/objects/%02x", 20)
	add("./test/case%d.js", 60)
	text, complete, ok := pathList(lines, "paths, by folder", 4000, 8000)
	if !ok || complete {
		t.Fatalf("complete %v, ok %v", complete, ok)
	}
	for _, want := range []string{"4086 paths, by folder", "./: node_modules/ 4000 .git/ 20 README.md",
		"\n./lib/: app.js view.js", "\n./my docs/: \"read me.txt\"", "\n./test/: case0.js", "case59.js"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "pkg1") {
		t.Error("node_modules is open")
	}

	// a folder with more names than fit: the small ones inside are listed
	lines = nil
	add("src/net/file%d.go", 1000)
	add("src/net/http/server%d.go", 700)
	add("src/net/http/internal/ascii/print%d.go", 2)
	add("src/net/mail/message%d.go", 5)
	text, complete, ok = pathList(lines, "paths, by folder", 4000, 8000)
	if !ok || complete || len(text) > 4000 || len(text) < 3500 || !strings.Contains(text, "\nsrc/net/: file0.go file1.go ") ||
		!strings.Contains(text, "\nsrc/net/http/: server0.go server1.go ") || !strings.Contains(text, "\nsrc/net/http/internal/ascii/: print0.go print1.go\nsrc/net/mail/: message0.go message1.go") || !regexp.MustCompile(`file\d+.go … and \d{3} more here\n`).MatchString(text) {
		t.Errorf("complete %v, ok %v, %d characters:\n%s", complete, ok, len(text), text)
	}
	lines = nil
	add("node_modules/library%d/index.js", 3000)
	text, complete, ok = pathList(lines, "paths, by folder", 4000, 8000)
	if !ok || complete || len(text) > 4000 || !regexp.MustCompile(`\nnode_modules/: library0/ 1 library1/ 1 [^…]+\n  … 2\d{3} more here …\n  [^…]+ library2999/ 1$`).MatchString(text) {
		t.Errorf("complete %v, ok %v, %d characters:\n%s", complete, ok, len(text), text)
	}
	lines = nil
	add("/usr/bin/program%d", 3000)
	text, complete, ok = pathList(append(lines, "find: /usr/bin/x: Permission denied"), "paths, by folder", 4000, 8000)
	if !ok || complete || len(text) > 4000 || len(text) < 3000 {
		t.Fatalf("complete %v, ok %v, %d characters", complete, ok, len(text))
	}
	if !strings.Contains(text, "/usr/bin/: program0 program1 ") || !regexp.MustCompile(` … and 2\d{3} more here\n`).MatchString(text) ||
		!strings.HasSuffix(text, "\nfind: /usr/bin/x: Permission denied") {
		t.Errorf("%s", text)
	}
}

func TestSameNameInManyFolders(t *testing.T) {
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, fmt.Sprintf("node_modules/library-%d/package.json", i))
	}
	lines = append(lines, "node_modules/library-7/node_modules/other/package.json", "node_modules/library-9/my-package.json")
	text, complete, ok := pathList(lines, "paths, by folder", 1000, 8000)
	if !ok || !complete || !strings.HasPrefix(text, "package.json is in these 201 folders of node_modules/, and that is the whole list:\nlibrary-0 library-1 ") {
		t.Fatalf("complete %v, ok %v: %s", complete, ok, text)
	}
	for _, want := range []string{" library-199", " library-7/node_modules/other", "\nother paths: node_modules/library-9/my-package.json"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

func TestLongNames(t *testing.T) {
	ls := func(date string) []string {
		lines := []string{"total 640", "drwxr-xr-x  40 ana  staff   1280 " + date + " .", "drwxr-xr-x  12 ana  staff    384 " + date + " .."}
		for i := 0; i < 80; i++ {
			lines = append(lines, fmt.Sprintf("-rw-r--r--@  1 ana  staff  %5d %s file%02d.txt", 100+i, date, i))
		}
		return append(lines, "drwxr-xr-x   3 ana  staff     96 "+date+" my photos",
			"lrwxr-xr-x   1 ana  staff      9 "+date+" python -> python3.9", "drwxr-xr-x   3 ana  staff     96 "+date+" src")
	}
	for _, date := range []string{"Dec 23 08:55", "Dec  3  2025", "23 dic 08:55", "2026-12-23 08:55", "déc. 23 08:55", "12月 23 08:55"} {
		text, complete, ok := listing(ls(date), 1000, 8000)
		if !ok || !complete {
			t.Errorf("%s: complete %v, ok %v", date, complete, ok)
			continue
		}
		for _, want := range []string{"All the 83 entries, only their names, and the exact size of the files in bytes:", "\nfolders (2): \"my photos\" src",
			"\nfiles (80): file00.txt 100, file01.txt 101,", "file79.txt 179", "\nlinks (1): python -> python3.9"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q in:\n%s", date, want, text)
			}
		}
	}

	// More names than fit: the first ones.
	long := []string{"total 9999"}
	for i := 0; i < 2000; i++ {
		long = append(long, fmt.Sprintf("-rwxr-xr-x  1 root  wheel  %d Dec 23 08:55 program%04d", 1000+i, i))
	}
	long = append(long, "drwxr-xr-x  1 root  wheel  96 Dec 23 08:55 z")
	text, complete, ok := listing(long, 4000, 8000)
	if !ok || complete || len(text) > 4000 || len(text) < 3700 ||
		!regexp.MustCompile(`^2001 entries, only the names, with a slash after the folders:\nprogram0000 program0001 [^…]+\n  … 1\d{3} more here …\n  [^…]+ program1999 z/$`).MatchString(text) {
		t.Errorf("complete %v, ok %v, %d characters:\n%.300s", complete, ok, len(text), text)
	}

	// In the order of the dates, or with something else, the lines stay.
	lines := ls("Dec 23 08:55")
	rand.New(rand.NewSource(1)).Shuffle(len(lines)-1, func(i, j int) { lines[i+1], lines[j+1] = lines[j+1], lines[i+1] })
	if text, _, ok := listing(lines, 1000, 8000); ok {
		t.Errorf("ls -lt lost its dates:\n%s", text)
	}
}

func TestSeveralFolders(t *testing.T) {
	entries := func(kind, format string, n int) (out []string) {
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf(kind+"  3 ana  staff  96 Dec 23 08:55 "+format, i))
		}
		return out
	}
	join := func(parts ...[]string) (out []string) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	own := append(entries("-rw-r--r--", "a%d.js", 5), "drwxr-xr-x  3 ana  staff  96 Dec 23 08:55 node_modules")
	two := join([]string{".:", "total 8"}, own, []string{"", "node_modules:", "total 0"}, entries("drwxr-xr-x", "library%03d", 200))
	text, complete, ok := listing(two, 1000, 8000)
	if !ok || !complete || !strings.HasPrefix(text, "All the 206 paths, by folder, without sizes or dates:\n./: a0.js a1.js a2.js a3.js a4.js\nnode_modules/: library000 library001 ") {
		t.Errorf("complete %v, ok %v:\n%.300s", complete, ok, text)
	}

	// ls -R, with the names that GNU and macOS give to the first folder
	names := func(n int) (out []string) {
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf("part%03d.go", i))
		}
		return out
	}
	for _, first := range [][]string{{"."}, {}} {
		var lines []string
		if len(first) > 0 {
			lines = append(lines, ".:")
		}
		lines = join(lines, []string{"cmd", "go.mod", "internal"}, []string{"", "./cmd:"}, names(40), []string{"", "./internal:", "deep"}, []string{"", "./internal/deep:"}, names(40))
		text, complete, ok := listing(lines, 1000, 8000)
		if !ok || !complete || !strings.Contains(text, "\ncmd/: part000.go part001.go ") || !strings.Contains(text, "\ninternal/deep/: part000.go ") || !strings.Contains(text, "folder:\n./: go.mod\n") {
			t.Errorf("%v: complete %v, ok %v:\n%.600s", first, complete, ok, text)
		}
	}
	report := join([]string{"Changed:"}, names(40), []string{"", "Ignored:"}, names(40))
	if text, _, ok := listing(report, 1000, 8000); ok {
		t.Errorf("a report taken for folders:\n%.300s", text)
	}
	dates := join([]string{".:", "total 8"}, own, []string{"", "node_modules:", "total 0"}, entries("drwxr-xr-x", "library%d", 200))
	rand.New(rand.NewSource(1)).Shuffle(200, func(i, j int) { dates[11+i], dates[11+j] = dates[11+j], dates[11+i] })
	if text, _, ok := listing(dates, 1000, 8000); ok {
		t.Errorf("ls -lt of two folders lost its dates:\n%.300s", text)
	}
}

func TestNotAListing(t *testing.T) {
	many := func(format string) (out []string) {
		for i := 0; i < 200; i++ {
			out = append(out, fmt.Sprintf(format, i))
		}
		return out
	}
	for name, lines := range map[string][]string{
		"words":       many("word%d"),
		"addresses":   many("https://example.com/page/%d"),
		"matches":     many("src/a.go:%d:func main() {"),
		"log":         many("2026-12-23 10:00:00 GET /users/%d 200"),
		"prose":       many("The file ./src/%d.go was not changed."),
		"sizes":       many("12K\t./src/%d.go"),
		"pods":        many("pod/server-%d   1/1   Running   0   5d"),
		"images":      many("ghcr.io/ana/image%d   latest   3f1b2c4d5e6f   2 weeks ago   1.2GB"),
		"prettier":    many("src/part%d.js 23ms (unchanged)"),
		"few paths":   many("./src/%d.go")[:20],
		"half errors": append(many("./src/%d.go"), many("find: ./x/%d: Permission denied")...),
	} {
		if text, _, ok := listing(lines, 1000, 4000); ok {
			t.Errorf("%s taken for a list of files:\n%.300s", name, text)
		}
	}
}

// Through the hook: the footer doesn't say that lines are missing when all the
// names are there.
func TestListingInTheHook(t *testing.T) {
	t.Setenv("TERSA_HOME", t.TempDir())
	var lines []string
	for i := 0; i < 250; i++ {
		lines = append(lines, fmt.Sprintf("./packages/interface/src/part%02d/component%d.tsx", i%25, i))
	}
	out, _, ok := shrink(result{cmd: "find . -name '*.tsx'", stdout: strings.Join(lines, "\n") + "\n"})
	if !ok || !strings.HasPrefix(out, "All the 250 paths, by folder:\n./packages/interface/src/part00/: component0.tsx component25.tsx ") {
		t.Fatalf("ok %v:\n%.400s", ok, out)
	}
	if !strings.Contains(out, "\n[whole output, to count or filter: `") || strings.Contains(out, "omitted lines") {
		t.Errorf("footer: %s", out[strings.LastIndex(out, "\n"):])
	}
}
