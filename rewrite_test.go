package main

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// The test program is also a tersa: the lines that the tests run call it with
// the path that selfCommand gives.
func TestMain(m *testing.M) {
	// with -cover, the programs of a line would write the same file at once,
	// and say so in the output that a test compares
	if dir := os.Getenv("GOCOVERDIR"); dir != "" {
		if own, err := os.MkdirTemp(dir, "run-"); err == nil {
			os.Setenv("GOCOVERDIR", own)
		}
	}
	if calledAsWrap(os.Args[0]) {
		os.Exit(wrapCommand(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "wrap" {
		os.Exit(wrapCommand(os.Args[2:]))
	}
	hideMistakes = false
	os.Exit(m.Run())
}

func TestRewriteCommand(t *testing.T) {
	W := selfCommand() + " wrap "
	yes := map[string]string{ // where tersa goes
		"npm test":                             "@npm test",
		"cd app && npm test 2>&1":              "cd app && @npm test 2>&1",
		"export CI=1; go test ./...":           "export CI=1; @go test ./...",
		"CI=1 npx jest --coverage":             "CI=1 @npx jest --coverage",
		`A="b c" D='e f' npm test`:             `A="b c" D='e f' @npm test`,
		"env A=1 npm test":                     "env A=1 @npm test",
		"time npm test":                        "time @npm test",
		"timeout -k 5 300 npm test":            "timeout -k 5 300 @npm test",
		"grep -rn 'a|b;c' src":                 "@grep -rn 'a|b;c' src",
		"npm run build && npm test || echo no": "@npm run build && @npm test || echo no",
		"npm test\ngit log -30":                "@npm test\n@git log -30",
		"npm ci >/dev/null && npm test":        "npm ci >/dev/null && @npm test",
		"npm test 2>/dev/null":                 "@npm test 2>/dev/null",
		"cat x | head -5; npm test":            "cat x | head -5; @npm test",
		"rm -rf dist && npm run build":         "rm -rf dist && @npm run build",
		"npm test # the tests; all of them":    "@npm test # the tests; all of them",
		"make -j$(nproc) all":                  "@make -j$(nproc) all",
		`pytest "$PWD/tests" -k 'a and b'`:     `@pytest "$PWD/tests" -k 'a and b'`,
		`pytest "$DIR/tests"`:                  `@pytest "$DIR/tests"`,
		"$(npm bin)/jest":                      "@$(npm bin)/jest",
		`"./node_modules/.bin/jest" --ci`:      `@"./node_modules/.bin/jest" --ci`,
		"npm test \\\n  -- --grep x":           "@npm test \\\n  -- --grep x",
		"curl -s http://x/y?a=1&b=2; npm test": "curl -s http://x/y?a=1&b=2; @npm test",
		"echo $((1+2)) && npm test":            "echo $((1+2)) && @npm test",
		"npm test -- -t \"it (works) $\"":      "@npm test -- -t \"it (works) $\"",
		"cd web && npm test 2>&1 | tail -40":   "cd web && @--tail=40 npm test 2>&1 | tail -40",
		"npx tsc --noEmit | head -n 50; ls":    "@--head=50 npx tsc --noEmit | head -n 50; @ls",
		"go test ./... |& tail --lines=100":    "@--tail=100 go test ./... |& tail --lines=100",
	}
	for line, want := range yes {
		want = strings.ReplaceAll(want, "@", W)
		if got, ok := rewriteCommand(line, rewriteOpts{goos: "linux"}); !ok || got != want {
			t.Errorf("%q: %v\n got %q\nwant %q", line, ok, got, want)
		}
	}
	no := []string{
		"", "cat main.go", "git diff", "git push", "node server.js", "npm test | tail -5", "npm test |& tee x", "npm test &", "npm test > out.txt",
		"npm test 2> errors.txt", "npm test &> out.txt", "npm test >& out.txt", "npm test >/dev/null", "npm test `x`", "(npm test)", "{ npm test; }",
		"for i in 1 2; do npm test; done", "if npm test; then echo; fi", "while npm test; do :; done", "f() { npm test; }", "function f { npm test; }",
		"case x in a) npm test;; esac", "[[ -f x ]] && npm test", "npm test 'unclosed", `npm test "unclosed`, "cat <<E\nnpm test\nE", "bash <(npm test)", "npm test <<< x",
		"npm test $'a\\'b'", "npm test\r\nls", "npm test # tersa:raw", "C:/x/tersa.exe wrap npm test; npm test", "/x/tersa wrap npm test; npm test", "npm test $ARGS", "npm test \"$@\"", "make $TARGET", "npm run $SCRIPT",
		"echo npm test", "sudo npm install", "xargs npm test", `'a\'npm test`,
		"npm test | tail -40 > out.txt", "npm test | tail -40 | grep x", "npm test | tee log | tail -40", "npm test | tail -f", "npm test | tail +40", "npm test | tail -$N",
		"npm test | tail -40 log.txt", "npm test > log | tail -40", "npm test | tail -40 &", "ls -R | head -20", "cat x | npm test | tail -40", "npm test | grep -c x",
	}
	for _, line := range no {
		if got, ok := rewriteCommand(line, rewriteOpts{goos: "linux"}); ok {
			t.Errorf("%q should be left alone, got %q", line, got)
		}
	}
	skip := func(p string) bool { return p == "npm" }
	if got, ok := rewriteCommand("npm test; go vet ./...", rewriteOpts{goos: "linux", skip: skip}); !ok || got != "npm test; "+W+"go vet ./..." {
		t.Errorf("skip: %q", got)
	}
	t.Setenv("TERSA_WRAP", "never")
	if _, ok := rewriteCommand("npm test", rewriteOpts{goos: "linux"}); ok {
		t.Error("TERSA_WRAP=never")
	}
}

func TestRewriteOnWindows(t *testing.T) {
	if strings.ContainsAny(selfCommand(), " '") {
		t.Skip("the path of the test program has spaces")
	}
	W := selfCommand() + " wrap "
	for line, want := range map[string]string{
		`npm test`:                            `@npm test`,
		`cd C:\work\app && npm test`:          `cd C:\work\app && @npm test`,
		`$env:CI="1"; npm test`:               `$env:CI="1"; @npm test`,
		`.\gradlew.bat build`:                 `@.\gradlew.bat build`,
		`npm test -- "a b" 2>&1`:              `@npm test -- "a b" 2>&1`,
		`npm test 2>&1 | tail -40`:            `@--tail=40 npm test 2>&1 | tail -40`,
		`npm test | tail -40`:                 ``,                                  // tersa couldn't tell where its errors go
		`npm test -- "50%"; go test ./...`:    `npm test -- "50%"; @go test ./...`, // cmd reads % even inside quotes
		`Set-Location web; pytest -k "x & y"`: ``,
	} {
		got, ok := rewriteCommand(line, rewriteOpts{goos: "windows"})
		if ok != (want != "") || ok && got != strings.ReplaceAll(want, "@", W) {
			t.Errorf("%s: %v %s", line, ok, got)
		}
	}
}

// With --wrap in Claude Code, what ends well is already shortened by the other
// hook, which must get the lines that this one can't handle whole.
func TestRewriteOnlyForWhatCanFail(t *testing.T) {
	W := selfCommand() + " wrap "
	for line, want := range map[string]string{
		"npm test":                          "@npm test",
		"cd web && npm run build && ls -R":  "cd web && @npm run build && @ls -R",
		"npm test; echo exit $?":            "@npm test; echo exit $?",
		"ls -R":                             "",
		"git log && grep -rn x .":           "",
		"npm test; cat big.txt":             "",
		"npm test && node seed.js":          "",
		"npm test | tail -5; npm run build": "",
		"npm test $ARGS":                    "",
		"npm test 2>&1 | tail -40":          "@--tail=40 npm test 2>&1 | tail -40",
		"cat x | tail -40; npm test":        "",
	} {
		got, ok := rewriteCommand(line, rewriteOpts{goos: "linux", after: true})
		if ok != (want != "") || ok && got != strings.ReplaceAll(want, "@", W) {
			t.Errorf("%q: %v %q", line, ok, got)
		}
	}
	skip := func(p string) bool { return p == "npm" || p == "grep" }
	if _, ok := rewriteCommand("npm test", rewriteOpts{goos: "linux", after: true, skip: skip}); ok {
		t.Error("a function can't be wrapped")
	}
	if got, ok := rewriteCommand("go test ./...; grep x y", rewriteOpts{goos: "linux", after: true, skip: skip}); !ok || got != W+"go test ./...; grep x y" {
		t.Errorf("%q", got)
	}
}

func TestKindOf(t *testing.T) {
	for want, lines := range map[cmdKind][]string{
		works: {
			"npm test", "npm t", "npm run test:unit", "npm run build:server", "npm --prefix web run lint", "npm -w web test", "npm test -- -w", "npm ci", "pnpm -r test", "pnpm --filter web build",
			"pnpm test", "yarn", "yarn jest", "yarn workspace web test", "yarn --cwd web build", "bun test", "bun run typecheck", "npx tsc --noEmit", "npx -y eslint@9 .", "npx vitest run",
			"npx jest --watch=false", "vitest --run", "node --test", "node --run test", "go test ./...", "go build ./cmd/server", "cargo +nightly test", "cargo clippy --all", "python3 -m pytest -q", "python -m unittest", "pytest", "uv run pytest -x",
			"uv run --frozen -- pytest", "poetry run mypy .", "bundle exec rspec", "make", "make -C web test", "make -f dev.mk all", "make build-server", "./gradlew :server:test", "gradle build", "mvn -B clean install", "./mvnw verify",
			"dotnet test", "docker build -t x .", "docker compose build", "docker compose -f dev.yml build web", "terraform plan", "bash -c 'cd x && npm test'", "sh -c 'npm run build'", "./node_modules/.bin/jest", "php artisan test", "./vendor/bin/phpunit",
			"vendor/bin/pest", "deno test", "mise run test", "just test", "turbo run build", "nx run-many -t test", "npx playwright test", "cmake --build build", "ctest --output-on-failure", "tsc -p .", "eslint . --fix", "helm lint x",
		},
		lists: {
			"ls -R", "find . -name x", "grep -rn x .", "rg -w x", "git log -30", "git -C x log", "git --no-pager log", "docker ps -a", "docker logs web", "docker compose logs web", "kubectl get pods -A", "kubectl logs x", "npm ls", "npm run",
			"pip list", "cargo tree", "gh pr list", "gh run view 12", "ps aux", "du -a .", "tree", "yarn why x",
		},
		unknown: {
			"", "npm", "npm start", "npm run dev", "npm run test:watch", "npm run watch:test", "npm run build:watch", "npm run test:server", "npm run test -- --watch", "npm test -- --watchAll", "npm run lint:serve", "npm run build:deploy", "npm publish", "npm exec -- evil",
			"npx evil", "npx -p evil jest", "npx vitest", "vitest", "jest --watch", "tsc -w", "tsc --watch", "npx tsc -w", "pnpm dev", "yarn dev", "bun x", "node server.js", "node --inspect x", "python app.py", "python3 -c x", "python manage.py runserver", "pytest --pdb-x --interactive",
			"make run", "make test-server", "make dev", "make serve", "make deploy", "make -C web run", "gradle bootRun", "./gradlew :app:run", "mvn spring-boot:run", "mvn deploy", "docker run x", "docker compose up", "docker logs -f web", "docker compose logs -f", "docker push x", "kubectl logs -f x",
			"kubectl get pods -w", "kubectl apply -f x", "kubectl delete pod x", "terraform apply", "find . -delete", "find . -exec rm {} +", "find . -fprint x", "fd -x rm", "rg --pre evil x", "git -c alias.log=!evil log", "git push", "git log --output=x",
			"git fetch --upload-pack=evil x", "git fetch ext::evil", "bash -c 'npm test; rm -rf x'", "bash -c 'npm test > x'", "bash -c 'source x; npm test'", "bash -c 'npm test $(evil)'", "bash -c 'make $X'", "bash x.sh", "cmake -E rm -rf x", "cargo run", "go run .", "uv run app.py", "playwright test --ui",
			"playwright test --debug", "turbo run dev", "nx run web:serve", "rails server", "cat x", "echo x", "gh pr merge 1", "gh pr create", "pip uninstall x",
		},
	} {
		for _, line := range lines {
			var words []string
			if cmds, ok := splitCommand(line, false); ok {
				words = cmds[0].words
			}
			if got := kindOf(words); got != want {
				t.Errorf("%q: kind %d, want %d", line, got, want)
			}
		}
	}
}

func TestShellNames(t *testing.T) {
	text := `
# Functions
npm () {
	load_nvm
}
function find {
  other
}
function yarn() { x; }
eval $'pnpm () \n{ \n    load\n}'
alias -- ls='ls -G'
alias grep='grep --color=auto'
alias make='make -j8'
alias rg='other --x'
alias -g tree='tree'
mygo () { go "$@"; }
`
	for name, want := range map[string]bool{"npm": true, "find": true, "yarn": true, "pnpm": true, "make": true, "rg": true, "ls": false, "grep": false, "tree": false, "go": false, "load": false} {
		if got := definesName(text, name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	// the agent's snapshot says it all; without one, the user's files and the PATH
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("npm() { lazy; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if names := shellNames(dir); !names("npm") || !names("surely-not-a-program") {
		t.Error("without a snapshot it reads the user's files")
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshot-zsh-1.sh"), []byte("go () {\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if names := shellNames(dir); !names("go") || names("npm") || names("surely-not-a-program") {
		t.Error("with a snapshot it reads nothing else")
	}
}

// fakes puts programs in the PATH that say how they were called.
func fakes(t testing.TB) (dir string) {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\nfor a in \"$0\" \"$@\"; do printf '[%s]' \"${a##*/}\"; done\necho \" in ${PWD##*/} X=$X\"\nread l && echo \"stdin: $l\"\necho \"problem\" >&2\nexit ${CODE:-0}\n"
	for _, n := range []string{"npm", "go", "make", "pytest", "npx"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" { // there a program needs an extension to be one, like the real npm.cmd
			if err := os.WriteFile(filepath.Join(bin, n+".cmd"), []byte("@exit /b 0\r\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, f := range []string{"web/a.txt", "web/b c.txt", "web/bin/jest"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TERSA_HOME", t.TempDir())
	return dir
}

func runIn(shell, dir, line string) string {
	c := exec.Command(shell, "-c", line)
	c.Dir = dir
	c.Stdin = strings.NewReader("typed\nmore\n")
	out, err := c.CombinedOutput()
	return fmt.Sprintf("%s%v", out, err)
}

// The rewritten line has to do exactly the same in the agent's shell: words,
// variables, folders, order and exit code.
func TestRewrittenLinesDoTheSame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	dir := fakes(t)
	lines := []string{
		`npm test`, `npm test -- "a  b" 'c "d"' e\ f`, `cd web && npm test *.txt; npm ls`, `X="1 2" npm test`, `X=1; export X; npm test`,
		`CODE=3 npm test`, `CODE=3 npm test || echo failed`, `CODE=3 npm test && echo never; echo after $?`, `CODE=3 npm test; exit $?`,
		`npm test 2>/dev/null`, `npm test 2>&1`, `npm test < /dev/null`, `X=5; npm test -- "$PWD/$X" -j$X`, `npm test -- "$(echo 'a b')/c"`, `N=npm; npm test -- '$N' "\$N" \$N`,
		"npm test \\\n  -- x", "npm test\nnpm ci", `web/bin/jest "$PWD/web"`, `"web/bin/jest" -t 'it''s'`, `npm test # npm ci`, `npm test -- a#b '#c'`,
		`cd web; cd ..; npm test; pwd | sed 's/.*\///'`, `! npm test`, `command npm test`, `env X=9 npm test`, `echo é ñ && npm test -- "ü 漢字"`,
		`npm test 2>&1 | tail -20`, `CODE=3 npm test | tail -n 20; echo $?`, `cd web && npm test 2>&1 | head -20 | cat; npm test 2>&1 | head -n 20 && go vet`,
		`npm test -- ""`, `npm test -- '' "" x`, `go test -run 'TestA|TestB' ./...`, `make -j$(echo 4) all`, `npm test;`, `npm test && true`, ` npm  test	--	x `,
	}
	for _, line := range lines {
		if _, ok := rewriteCommand(line, rewriteOpts{goos: "linux"}); !ok {
			t.Errorf("%q was not rewritten", line)
		}
	}
	var all sync.WaitGroup
	for _, sh := range []string{"sh", "bash", "zsh", "dash", "ksh"} {
		if hasCommand(sh) {
			all.Add(1)
			go func(sh string) {
				defer all.Done()
				sameInShell(t, sh, dir, lines)
			}(sh)
		}
	}
	all.Wait()
}

func sameInShell(t *testing.T, sh, dir string, lines []string) {
	for _, line := range lines {
		changed, _ := rewriteCommand(line, rewriteOpts{goos: "linux"})
		want, got := runIn(sh, dir, line), runIn(sh, dir, changed)
		if badSyntax := strings.Contains(want, "unexpected") || strings.Contains(want, "parse error") || strings.Contains(want, "yntax error"); got != want && !badSyntax {
			t.Errorf("%s: %q\n got %q\nwant %q", sh, line, got, want)
		}
	}
}

// Random lines made of awkward pieces: whatever is rewritten does the same.
func TestRandomLinesDoTheSame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	dir := fakes(t)
	pieces := []string{
		"npm test", "npm ci", "go vet", "make all", "echo a", "cd web", "cd ..", "true", "false", " ", " ", " ", "&&", "||", ";", "\n", "|", " cat", "2>&1", "2>/dev/null", ">/dev/null", "</dev/null",
		"'a b'", `"c d"`, `"$X"`, "$X", "${X}", "$(echo 1)", `"$(echo "2 3")"`, "| tail -20", "2>&1 | tail -n 30", `\'`, `\"`, `\ `, "\\\n", "'", `"`, "#", "# x", "*", "?", "~", "=", "X=1", "(", ")", "{", "}", "if", "then", "fi", "!", "$", "`", "-j", "--", "<", ">", "$$",
	}
	n := envInt("TERSA_RANDOM_LINES", 60)
	r := rand.New(rand.NewSource(int64(envInt("TERSA_RANDOM_SEED", 1))))
	var lines []string
	put := regexp.MustCompile(regexp.QuoteMeta(selfCommand()+" wrap ") + `(--(tail|head)=\d+ )?`) // what tersa adds
	for tries := 0; len(lines) < n && tries < n*400; tries++ {
		var b strings.Builder
		for k := 2 + r.Intn(9); k > 0; k-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
			if r.Intn(2) == 0 {
				b.WriteByte(' ')
			}
		}
		line := b.String()
		changed, ok := rewriteCommand(line, rewriteOpts{goos: "linux"})
		if !ok || strings.Contains(line, "$$") || line[0] == '-' { // an option for the shell
			continue
		}
		if back := put.ReplaceAllString(changed, ""); back != line {
			t.Fatalf("%q lost something: %q", line, back)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		t.Error("no line was rewritten")
	}
	for _, sh := range strings.Fields(envOr("TERSA_RANDOM_SHELLS", "sh")) {
		var all sync.WaitGroup
		for part := 0; part < 4; part++ {
			all.Add(1)
			go func(some []string) {
				defer all.Done()
				sameInShell(t, sh, dir, some)
			}(lines[part*len(lines)/4 : (part+1)*len(lines)/4])
		}
		all.Wait()
	}
}
