package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var symbolRes = map[string][]*regexp.Regexp{}

func addLang(exts string, pats ...string) {
	var res []*regexp.Regexp
	for _, p := range pats {
		res = append(res, regexp.MustCompile(p))
	}
	for _, e := range strings.Split(exts, ",") {
		symbolRes[e] = res
	}
}

func init() {
	addLang("go", `^func\s`, `^type\s+\w+`, `^\t?(var|const)\s+[A-Z]\w*\s`)
	addLang("py", `^\s*(async\s+)?def\s+\w+`, `^\s*class\s+\w+`)
	addLang("js,jsx,ts,tsx,mjs,cjs,vue,svelte",
		`^\s*(export\s+)?(default\s+)?(async\s+)?function\b`,
		`^\s*(export\s+)?(default\s+)?(abstract\s+)?class\s+\w+`,
		`^\s*(export\s+)?(const|let|var)\s+\w+\s*(:[^=]+)?=\s*(async\s*)?(\([^)]*\)|\w+)\s*(:[^=]+)?=>`,
		`^\s*(export\s+)?(const|let|var)\s+\w+\s*=\s*(async\s+)?function\b`,
		`^\s*(export\s+)?(declare\s+)?(interface|type|enum|namespace)\s+\w+`,
		`^\s{2,4}(public\s+|private\s+|protected\s+|static\s+|async\s+|get\s+|set\s+|readonly\s+)*(constructor|[a-zA-Z_$][\w$]*)\s*(<[^>]*>)?\([^;]*\)\s*(:\s*[^={]+)?\{\s*$`)
	addLang("swift", `^\s*(@\w+\s+)*((public|private|internal|fileprivate|open|final|static|override|mutating|nonisolated)\s+)*(class|struct|enum|protocol|extension|actor|func|init)\b`)
	addLang("kt,kts", `^\s*((public|private|internal|protected|open|abstract|override|suspend|data|sealed|inline)\s+)*(class|interface|object|fun|enum class)\b`)
	addLang("java,cs", `^\s*((public|private|protected|internal|static|abstract|final|override|virtual|async|sealed|partial)\s+)+[\w<>\[\],.? ]+\s+\w+\s*\(`, `^\s*((public|private|protected|internal|static|abstract|final|sealed|partial)\s+)*(class|interface|enum|record|struct)\s+\w+`)
	addLang("rs", `^\s*(pub(\([\w:]+\))?\s+)?(async\s+)?(unsafe\s+)?(fn|struct|enum|trait|impl|mod|macro_rules!)\b`)
	addLang("rb", `^\s*(def|class|module)\s`)
	addLang("php", `^\s*((public|private|protected|static|abstract|final)\s+)*function\s+\w+`, `^\s*(abstract\s+|final\s+)?(class|interface|trait)\s+\w+`)
	addLang("c,h,cc,cpp,hpp,m,mm", `^[A-Za-z_][\w\s\*:<>,]*\s\**[A-Za-z_][\w:]*\s*\([^;]*$`, `^(typedef\s+)?(struct|class|enum|union)\s+\w+`, `^@(interface|implementation|protocol)\b`)
	addLang("md,markdown,mdx", `^#{1,6}\s`)
	addLang("sh,bash,zsh", `^\s*(function\s+)?[\w-]+\s*\(\)\s*\{`, `^\s*function\s+[\w-]+`)
	addLang("sql", `(?i)^\s*(create|alter)\s+(or\s+replace\s+)?(table|view|procedure|proc|function|index|trigger)\b`)
	addLang("yaml,yml,toml", `^[A-Za-z_\[][^:=]*[:=]?\s*$`, `^[A-Za-z_][\w.-]*\s*[:=]`)
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, ".venv": true, "venv": true, "__pycache__": true,
	"dist": true, "build": true, ".build": true, "DerivedData": true, "Pods": true,
	".next": true, ".nuxt": true, "target": true, "vendor": true, ".gradle": true,
	".idea": true, ".vscode": true, "coverage": true, ".cache": true, ".turbo": true,
}

// Outline returns a compact map of a file (symbols with line numbers) or of a
// directory (tree with file counts), so the agent can read only what it needs.
func Outline(path string, maxChars, depth int) (string, error) {
	if maxChars <= 0 {
		maxChars = 8000
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		if depth <= 0 {
			depth = 3
		}
		return outlineDir(path, maxChars, depth), nil
	}
	return outlineFile(path, info.Size(), maxChars)
}

func outlineFile(path string, size int64, maxChars int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	res := symbolRes[ext]
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	var syms []string
	var head []string
	n := 0
	for sc.Scan() {
		n++
		l := sc.Text()
		if n <= 15 {
			head = append(head, fmt.Sprintf("%d: %s", n, shortenLine(l, 160)))
		}
		for _, re := range res {
			if re.MatchString(l) {
				t := strings.TrimRight(l, " \t{")
				syms = append(syms, fmt.Sprintf("%d: %s", n, shortenLine(strings.ReplaceAll(t, "\t", "  "), 160)))
				break
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %d lines · %s\n", path, n, humanSize(size))
	if len(syms) == 0 {
		b.WriteString("(no symbols recognized; first lines)\n")
		syms = head
	}
	for i, s := range syms {
		if b.Len()+len(s) > maxChars {
			fmt.Fprintf(&b, "… +%d more symbols", len(syms)-i)
			break
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func outlineDir(root string, maxChars, depth int) string {
	var b strings.Builder
	var walk func(dir, indent string, level int)
	totalFiles := 0
	walk = func(dir, indent string, level int) {
		if b.Len() > maxChars {
			return
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(ents, func(i, j int) bool {
			if ents[i].IsDir() != ents[j].IsDir() {
				return ents[i].IsDir()
			}
			return ents[i].Name() < ents[j].Name()
		})
		var files []string
		for _, e := range ents {
			name := e.Name()
			if e.IsDir() {
				if skipDirs[name] {
					fmt.Fprintf(&b, "%s%s/ (skipped)\n", indent, name)
					continue
				}
				cnt := countFiles(filepath.Join(dir, name), 5000)
				fmt.Fprintf(&b, "%s%s/ (%s)\n", indent, name, cnt)
				if level < depth {
					walk(filepath.Join(dir, name), indent+"  ", level+1)
				}
				continue
			}
			totalFiles++
			if strings.HasPrefix(name, ".") && name != ".env.example" && name != ".gitignore" {
				continue
			}
			files = append(files, name)
		}
		if len(files) == 0 {
			return
		}
		line := indent + strings.Join(files, "  ")
		if len(files) > 40 {
			line = indent + strings.Join(files[:40], "  ") + fmt.Sprintf("  … +%d", len(files)-40)
		}
		b.WriteString(wrap(line, indent, 140))
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "%s/\n", strings.TrimRight(root, "/"))
	walk(root, "  ", 1)
	s := strings.TrimRight(b.String(), "\n")
	if len(s) > maxChars {
		s = s[:maxChars] + "\n… (cut; ask for a subdirectory or a smaller depth)"
	}
	return s
}

func countFiles(dir string, limit int) string {
	n := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && skipDirs[d.Name()] && p != dir {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			n++
			if n >= limit {
				return filepath.SkipAll
			}
		}
		return nil
	})
	if n >= limit {
		return fmt.Sprintf("%d+ files", limit)
	}
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

func wrap(line, indent string, width int) string {
	if len(line) <= width {
		return line
	}
	words := strings.Fields(line)
	var b strings.Builder
	cur := indent
	for _, w := range words {
		if len(cur)+len(w)+2 > width && strings.TrimSpace(cur) != "" {
			b.WriteString(strings.TrimRight(cur, " "))
			b.WriteByte('\n')
			cur = indent
		}
		cur += w + "  "
	}
	b.WriteString(strings.TrimRight(cur, " "))
	return b.String()
}
