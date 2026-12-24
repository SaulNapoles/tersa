package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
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

func storeDir() string { return filepath.Join(homeDir(), "out") }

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
	w := bufio.NewWriter(f)
	fmt.Fprintf(w, "# %s\n", strings.ReplaceAll(header, "\n", " "))
	for _, l := range lines {
		w.WriteString(l)
		w.WriteByte('\n')
	}
	w.Flush()
	f.Close()
	go pruneStore()
	return id
}

func pruneStore() {
	for _, dir := range []string{storeDir(), tempStoreDir()} {
		pruneDir(dir)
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
	header, lines, err := loadOutput(o.ID)
	if err != nil {
		return "", err
	}
	from, to, err := parseRange(o.Lines, len(lines))
	if err != nil {
		return "", err
	}
	if o.MaxChars <= 0 {
		o.MaxChars = 12000
	}
	keep := make([]bool, len(lines)+1)
	if o.Grep != "" {
		re, err := regexp.Compile(o.Grep)
		if err != nil {
			return "", fmt.Errorf("invalid regexp: %v", err)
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
			return fmt.Sprintf("%s\n(no matches for %q in lines %d-%d of %d)", header, o.Grep, from, to, len(lines)), nil
		}
	} else {
		for i := from; i <= to; i++ {
			keep[i] = true
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %d lines\n", header, len(lines))
	prev := 0
	for i := from; i <= to; i++ {
		if !keep[i] {
			continue
		}
		if prev != 0 && i != prev+1 {
			b.WriteString("--\n")
		}
		line := fmt.Sprintf("%d: %s\n", i, shortenLine(lines[i-1], 600))
		if b.Len()+len(line) > o.MaxChars {
			fmt.Fprintf(&b, "… [stopped at line %d; ask for lines=%d-%d]\n", i-1, i, to)
			break
		}
		b.WriteString(line)
		prev = i
	}
	return strings.TrimRight(b.String(), "\n"), nil
}
