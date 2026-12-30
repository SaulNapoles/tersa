package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	storeMaxAge   = 48 * time.Hour
	storeMaxFiles = 300
)

func homeDir() string {
	if d := os.Getenv("TERSA_HOME"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil { // ~/Library/Caches on macOS
		return filepath.Join(d, "tersa")
	}
	return filepath.Join(os.TempDir(), "tersa")
}

func storeDir() string    { return filepath.Join(homeDir(), "out") }
func sessionsDir() string { return filepath.Join(homeDir(), "sessions") }

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func tempStoreDir() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("tersa-%d", os.Getuid()))
}

// privateDir creates a folder if needed. Outputs can hold secrets: it is false
// for a folder that others can open.
func privateDir(dir string) bool {
	if os.MkdirAll(dir, 0o700) != nil {
		return false
	}
	st, err := os.Lstat(dir)
	return err == nil && st.IsDir() && (runtime.GOOS == "windows" || st.Mode().Perm()&0o077 == 0)
}

func createOutput(dir, id string) *os.File {
	if !privateDir(dir) {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, id+".log"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return nil
	}
	return f
}

// saveOutput writes the cleaned lines (so line numbers match the digest)
// plus a one-line header, and returns the id. Errors are non-fatal.
func saveOutput(header string, lines []string) string {
	id := newID()
	f := createOutput(storeDir(), id)
	if f == nil { // some agents run commands in a sandbox that only allows the temp folder
		f = createOutput(tempStoreDir(), id)
	}
	if f == nil {
		return ""
	}
	if !writeOutput(f, header, lines) {
		id = ""
	}
	pruneStore() // not in the background: a hook ends right after this
	return id
}

// writeOutput fills and closes f. Half a copy (the disk is full) is deleted:
// what is cut from an output has to be in its copy.
func writeOutput(f *os.File, header string, lines []string) bool {
	w := bufio.NewWriter(f) // it remembers the first error until Flush
	fmt.Fprintf(w, "# %s\n", strings.ReplaceAll(header, "\n", " "))
	for _, l := range lines {
		w.WriteString(l)
		w.WriteByte('\n')
	}
	err := w.Flush()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err == nil
}

func pruneStore() {
	for _, dir := range []string{storeDir(), tempStoreDir()} {
		pruneDir(dir)
	}
	pruneSessions()
}

// pruneSessions deletes the variables that a server left behind when it was
// killed: they can hold secrets, like the outputs.
func pruneSessions() {
	ents, _ := os.ReadDir(sessionsDir())
	for _, e := range ents {
		pid, _, _ := strings.Cut(e.Name(), "-")
		n, err := strconv.Atoi(pid)
		info, ierr := e.Info()
		if err == nil && ierr == nil && time.Since(info.ModTime()) > storeMaxAge && !isAlive(n) {
			os.Remove(filepath.Join(sessionsDir(), e.Name()))
		}
	}
}

func pruneDir(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fi struct {
		name string
		mod  time.Time
	}
	var files []fi
	for _, e := range ents {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".log") {
			files = append(files, fi{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i, f := range files {
		if i >= storeMaxFiles || time.Since(f.mod) > storeMaxAge {
			os.Remove(filepath.Join(dir, f.name))
		}
	}
}

// deleteSaved deletes the outputs and variables that tersa saved, which can
// hold secrets, and says how many outputs there were. It only touches files
// that tersa names: TERSA_HOME can be a folder with something else in it. The
// stats stay. With dry it only counts.
func deleteSaved(dry bool) (outputs int, err error) {
	remove := func(path string) bool {
		if dry {
			return true
		}
		rerr := os.Remove(path)
		if rerr != nil && !os.IsNotExist(rerr) && err == nil {
			err = rerr
		}
		return rerr == nil
	}
	if !dry {
		collectUsage() // the stats written in the temp folder
	}
	for _, dir := range []string{storeDir(), tempStoreDir()} {
		if st, lerr := os.Lstat(dir); lerr != nil || dir == tempStoreDir() && !st.IsDir() {
			continue // others can write in the temp folder: don't follow a link
		}
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			id, ok := strings.CutSuffix(e.Name(), ".log")
			if ok && idRe.MatchString(id) && remove(filepath.Join(dir, e.Name())) {
				outputs++
			}
		}
	}
	ents, _ := os.ReadDir(sessionsDir())
	for _, e := range ents {
		m := sessionFileRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		// a server that still runs deletes its own when it ends
		if pid, perr := strconv.Atoi(m[1]); perr == nil && !isAlive(pid) {
			remove(filepath.Join(sessionsDir(), e.Name()))
		}
	}
	for _, a := range agentList() {
		if f := seenFile(a.id); fileExists(f) {
			remove(f)
		}
	}
	if !dry { // the folders, if nothing else is in them
		for _, dir := range []string{storeDir(), tempStoreDir(), sessionsDir(), homeDir()} {
			_ = os.Remove(dir)
		}
	}
	return outputs, err
}

var sessionFileRe = regexp.MustCompile(`^(\d+)-[0-9a-f]{8}\.(env|cwd)$`)

var idRe = regexp.MustCompile(`^[0-9a-f]{8}$`)

func loadOutput(id string) (header string, lines []string, err error) {
	if !idRe.MatchString(id) {
		return "", nil, fmt.Errorf("invalid id: %q", id)
	}
	data, err := os.ReadFile(filepath.Join(storeDir(), id+".log"))
	if err != nil {
		data, err = os.ReadFile(filepath.Join(tempStoreDir(), id+".log"))
	}
	if err != nil {
		return "", nil, fmt.Errorf("output %s not found (outputs are kept 48 h)", id)
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > 0 && strings.HasPrefix(all[0], "# ") {
		header, all = strings.TrimPrefix(all[0], "# "), all[1:]
	}
	return header, all, nil
}

// ShowOptions selects part of a stored output.
type ShowOptions struct {
	ID       string
	Lines    string // "A-B", "A-", "-B" or "A"
	Grep     string // regexp
	Context  int
	MaxChars int
	All      bool // every line as it was saved: no limit, header or line numbers
}

func parseRange(s string, n int) (int, int, error) {
	if s == "" {
		return 1, n, nil
	}
	a, b, found := strings.Cut(s, "-")
	from, to := 1, n
	var err error
	if a != "" {
		if from, err = strconv.Atoi(strings.TrimSpace(a)); err != nil {
			return 0, 0, fmt.Errorf("invalid range %q", s)
		}
	}
	if !found {
		to = from
	} else if b != "" {
		if to, err = strconv.Atoi(strings.TrimSpace(b)); err != nil {
			return 0, 0, fmt.Errorf("invalid range %q", s)
		}
	}
	if from < 1 {
		from = 1
	}
	if to > n {
		to = n
	}
	return from, to, nil
}

// Show returns numbered lines of a stored output, filtered by range and/or regexp.
func Show(o ShowOptions) (string, error) {
	text, _, err := show(o)
	return text, err
}

// show is Show, and says how many characters of what was asked for are missing.
func show(o ShowOptions) (text string, cut int, err error) {
	header, lines, err := loadOutput(o.ID)
	if err != nil {
		return "", 0, err
	}
	if o.All {
		if o.Lines != "" || o.Grep != "" {
			return "", 0, errors.New("--all prints the whole output: use it without -l and -g, and pipe it to filter")
		}
		return strings.Join(lines, "\n"), 0, nil
	}
	from, to, err := parseRange(o.Lines, len(lines))
	if err != nil {
		return "", 0, err
	}
	if o.MaxChars <= 0 {
		o.MaxChars = 12000
	}
	keep := make([]bool, len(lines)+1)
	if o.Grep != "" {
		re, err := regexp.Compile(o.Grep)
		if err != nil {
			return "", 0, fmt.Errorf("invalid regexp: %v", err)
		}
		hits := 0
		for i := from; i <= to; i++ {
			if re.MatchString(lines[i-1]) {
				hits++
				for j := i - o.Context; j <= i+o.Context; j++ {
					if j >= from && j <= to {
						keep[j] = true
					}
				}
			}
		}
		if hits == 0 {
			return fmt.Sprintf("%s\n(no matches for %q in lines %d-%d of %d)", header, o.Grep, from, to, len(lines)), 0, nil
		}
	} else {
		for i := from; i <= to; i++ {
			keep[i] = true
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %d lines\n", header, len(lines))
	prev, full := 0, false
	for i := from; i <= to; i++ {
		if !keep[i] {
			continue
		}
		if full {
			cut += utf8.RuneCountInString(lines[i-1]) + 1
			continue
		}
		if prev != 0 && i != prev+1 {
			b.WriteString("--\n")
		}
		short := shortenLine(lines[i-1], 600)
		line := fmt.Sprintf("%d: %s\n", i, short)
		if b.Len()+len(line) > o.MaxChars {
			fmt.Fprintf(&b, "… [stopped at line %d; ask for lines=%d-%d]\n", i-1, i, to)
			full = true
			cut += utf8.RuneCountInString(lines[i-1]) + 1
			continue
		}
		if short != lines[i-1] {
			cut += utf8.RuneCountInString(lines[i-1]) - utf8.RuneCountInString(short)
		}
		b.WriteString(line)
		prev = i
	}
	return strings.TrimRight(b.String(), "\n"), cut, nil
}

// showCommand is `tersa show`. What is missing is said on stderr: in a pipe,
// a warning on stdout only reaches the next program, and a count comes out
// wrong without anyone knowing.
func showCommand(args []string, stdout, stderr io.Writer) int {
	const usage = "usage: tersa show ID [-l A-B] [-g regex] [-C n] | tersa show ID --all"
	if len(args) > 1 && (args[0] == "--all" || args[0] == "-all") {
		args = append([]string{args[1], args[0]}, args[2:]...)
	}
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(stderr, "tersa:", usage)
		return 1
	}
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := ShowOptions{ID: args[0]}
	fs.StringVar(&o.Lines, "l", "", "line range A-B")
	fs.StringVar(&o.Grep, "g", "", "regexp")
	fs.IntVar(&o.Context, "C", 2, "lines of context around each match")
	fs.IntVar(&o.MaxChars, "max", 12000, "output budget in characters")
	fs.BoolVar(&o.All, "all", false, "the whole output, without limit or line numbers, to count or filter")
	if fs.Parse(args[1:]) != nil {
		return 2
	}
	out, cut, err := show(o)
	if err != nil {
		fmt.Fprintln(stderr, "tersa:", err)
		return 1
	}
	fmt.Fprintln(stdout, out)
	if cut > 0 {
		fmt.Fprintf(stderr, "tersa: %d characters are missing here. To count or filter, use the whole output: %s show %s --all | …\n", cut, selfCommand(), o.ID)
	}
	return 0
}
