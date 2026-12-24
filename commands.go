package main

import (
	"regexp"
	"strings"
)

// Which commands are worth wrapping before they run. They have to end by
// themselves and be able to print a lot. When in doubt the answer is no, and
// the command runs as if tersa wasn't there.

type cmdKind int

const (
	unknown cmdKind = iota
	lists           // listings and searches: they print what there is and rarely fail
	works           // tests, builds, linters and installs: their failures are long
)

// Tools and the first arguments that make them long and finite, separated by
// spaces. An empty text means any argument.
var workTools = map[string]string{
	"go":         "test build vet mod get install generate",
	"cargo":      "test t build b check c clippy update doc bench fetch nextest install fmt llvm-cov",
	"pip":        "install download check wheel",
	"uv":         "sync pip lock add build",
	"poetry":     "install update lock add build check",
	"pdm":        "install sync update lock add build",
	"pipenv":     "install sync update lock check",
	"conda":      "install update",
	"dotnet":     "build test restore publish pack format",
	"swift":      "build test package",
	"docker":     "build pull buildx",
	"podman":     "build pull",
	"terraform":  "plan validate init test",
	"tofu":       "plan validate init test",
	"pulumi":     "preview",
	"helm":       "lint template dependency",
	"brew":       "install reinstall update upgrade",
	"bundle":     "install update",
	"composer":   "install update require validate",
	"mix":        "test compile deps.get format credo dialyzer",
	"flutter":    "test build analyze pub",
	"dart":       "test analyze pub format compile",
	"deno":       "test lint check fmt compile install cache",
	"next":       "build lint",
	"nuxt":       "build typecheck generate",
	"astro":      "build check",
	"ng":         "build lint",
	"vite":       "build",
	"playwright": "test install",
	"cypress":    "run verify",
	"prisma":     "generate validate format",
	"nx":         "test build lint run run-many affected",
	"turbo":      "run build test lint",
	"lerna":      "run bootstrap",
	"rails":      "test",
	"bazel":      "build test",
	"bazelisk":   "build test",
	"zig":        "build test",
	"pre-commit": "run install",

	"jest": "", "mocha": "", "ava": "", "jasmine": "", "eslint": "", "tsc": "", "vue-tsc": "", "svelte-check": "",
	"prettier": "", "biome": "", "oxlint": "", "stylelint": "", "markdownlint": "", "markdownlint-cli2": "",
	"webpack": "", "rollup": "", "esbuild": "", "tsup": "", "lint-staged": "",
	"pytest": "", "tox": "", "nox": "", "ruff": "", "mypy": "", "pylint": "", "flake8": "", "black": "",
	"isort": "", "bandit": "", "pyright": "", "basedpyright": "", "sqlfluff": "",
	"golangci-lint": "", "staticcheck": "", "gotestsum": "",
	"make": "", "gmake": "", "ninja": "", "cmake": "", "ctest": "", "meson": "", "scons": "",
	"gcc": "", "g++": "", "cc": "", "c++": "", "clang": "", "clang++": "", "rustc": "", "javac": "", "kotlinc": "",
	"mvn": "", "mvnw": "", "mvnd": "", "gradle": "", "gradlew": "", "sbt": "", "ant": "", "ktlint": "", "detekt": "",
	"xcodebuild": "", "swiftlint": "",
	"rspec": "", "rake": "", "rubocop": "", "standardrb": "",
	"phpunit": "", "pest": "", "paratest": "", "phpstan": "", "psalm": "", "pint": "", "php-cs-fixer": "", "ecs": "",
	"shellcheck": "", "hadolint": "", "yamllint": "", "actionlint": "", "ansible-lint": "",
}

var listTools = map[string]string{
	"git":       "log shortlog reflog ls-files ls-tree fetch pull",
	"go":        "list doc",
	"cargo":     "tree",
	"pip":       "list freeze show",
	"uv":        "tree",
	"poetry":    "show",
	"conda":     "list",
	"docker":    "ps images logs",
	"podman":    "ps images logs",
	"kubectl":   "get describe logs top events",
	"oc":        "get describe logs status",
	"helm":      "list status history",
	"terraform": "show providers",
	"tofu":      "show providers",
	"brew":      "list info outdated deps",
	"bundle":    "list outdated",
	"composer":  "show outdated",
	"rails":     "routes",

	"ls": "", "find": "", "fd": "", "tree": "", "du": "", "df": "", "ps": "", "lsof": "",
	"grep": "", "egrep": "", "fgrep": "", "rg": "", "ag": "", "ack": "",
}

// runners start another program. sub is the word that makes them one, if they
// need it; options can come before the program and have no value of their own.
var runners = map[string]struct{ sub, options string }{
	"npx":    {"", "-y --yes --no --no-install --offline --prefer-offline"},
	"bunx":   {"", "--bun"},
	"uvx":    {"", ""},
	"pipx":   {"run", ""},
	"uv":     {"run", "--frozen --locked --no-sync --isolated --all-extras --all-groups --dev --no-dev -q --quiet --"},
	"poetry": {"run", ""},
	"pdm":    {"run", ""},
	"pipenv": {"run", ""},
	"hatch":  {"run", ""},
	"rye":    {"run", ""},
	"bundle": {"exec", ""},
	"mise":   {"exec x", "--"},
	"npm":    {"exec x", "-y --yes --no --"},
	"pnpm":   {"exec dlx", ""},
	"yarn":   {"exec dlx", ""},
	"bun":    {"x", ""},
}

// optionValues are options followed by a value that says nothing about how
// long the command runs, such as a folder.
var optionValues = map[string]string{
	"git":    "-C",
	"make":   "-C -f -j",
	"gmake":  "-C -f -j",
	"ninja":  "-C -f -j",
	"gradle": "-p -b", "gradlew": "-p -b",
	"mvn": "-pl -P -f -s -rf", "mvnw": "-pl -P -f -s -rf", "mvnd": "-pl -P -f -s -rf",
	"kubectl": "-n --namespace --context", "oc": "-n --namespace --context", "helm": "-n --namespace",
	"npm": "--prefix -w --workspace -C --loglevel", "pnpm": "--filter -F -C --dir", "yarn": "--cwd", "bun": "--cwd --filter",
	"docker compose": "-f -p --profile --env-file --project-directory",
}

const (
	setupWords = "cd pushd popd export source . set unset umask ulimit"
	quietWords = "echo printf true false : pwd date sleep test [ mkdir exit"
	// the first argument can be the name of something that doesn't end
	taskTools = "make gmake ninja rake gradle gradlew mvn mvnw mvnd sbt ant nx turbo lerna"
	// -w means watch
	watchTools = "tsc vue-tsc mocha vitest webpack rollup kubectl oc ava"
)

var (
	assignRe = regexp.MustCompile(`(?s)^[A-Za-z_]\w*\+?=`)
	pythonRe = regexp.MustCompile(`^(python[\d.]*|py)$`)
	pipRe    = regexp.MustCompile(`^pip[\d.]*$`)

	// names of scripts and tasks that end by themselves…
	scriptRe = regexp.MustCompile(`(^|[:_./-])(tests?|build|lint|checks?|type-?check|types|tsc|ci|compile|format|fmt|e2e|unit|integration|coverage|verify|validate|eslint|prettier|jest|vitest|mocha|spec)([:_./-]|$)`)
	// …those that don't, and those that don't unless they only build something
	endlessRe = regexp.MustCompile(`(?i)(^|[:_./-])(watch|dev|develop|serve|start|run-?server|bootrun|preview|storybook)([:_./-]|$)`)
	opensRe   = regexp.MustCompile(`(?i)(^|[:_./-])(server|ui|debug|open|up|login|shell|console|repl)([:_./-]|$)`)
	buildsRe  = regexp.MustCompile(`^(build|compile|lint|type|check|format|fmt)`)
	// a rule that allows "tersa wrap" must not allow these
	changesRe = regexp.MustCompile(`(?i)(^|[:_./-])(deploy|publish|release|push|apply|destroy|drop|rollback|migrate|seed)([:_./-]|$)`)

	// options that keep a command open
	openOptionRe = regexp.MustCompile(`^--(watch(All)?|follow|interactive|ui|serve|inspect(-brk)?|web|headed|debug-brk)(=|$)`)
	offRe        = regexp.MustCompile(`=(false|0|no)$`)

	// arguments that make a listing command write files or run others
	actsRe = regexp.MustCompile(`^(-exec(dir)?|-ok(dir)?|-delete|-fprint.*|-fls|--pre(=.*)?|--hostname-bin.*|--output(=.*)?|--upload-pack.*|--exec-path.*|--exec(-batch)?(=.*)?|ext::.*)$`)
)

func hasWord(list, w string) bool { return w != "" && contains(strings.Fields(list), w) }

// programAt is where the program's name is in a command, after variables and
// words such as time.
func programAt(w []string) int {
	i := 0
	for i < len(w) {
		switch {
		case assignRe.MatchString(w[i]) || hasWord("! time command env", w[i]):
			i++
		case w[i] == "timeout" || w[i] == "gtimeout":
			for i++; i < len(w) && strings.HasPrefix(w[i], "-"); i++ {
				if w[i] == "-k" || w[i] == "-s" {
					i++
				}
			}
			i++ // how long
		default:
			return i
		}
	}
	return len(w)
}

func isSetup(w []string) bool {
	i := programAt(w)
	return i == len(w) || hasWord(setupWords, w[i]) || w[i] == "nvm" && i+1 < len(w) && w[i+1] == "use"
}

func isQuiet(w []string) bool { return hasWord(quietWords, w[0]) }

// kindOf classifies a command by its words.
func kindOf(w []string) cmdKind {
	if len(w) == 0 {
		return unknown
	}
	name, args := baseName(w[0]), w[1:]
	if i := strings.IndexByte(name, '@'); i > 0 { // npx eslint@9
		name = name[:i]
	}
	for _, a := range args {
		if openOptionRe.MatchString(a) && !offRe.MatchString(a) || a == "-w" && hasWord(watchTools, name) {
			return unknown
		}
	}
	if r, ok := runners[name]; ok && (r.sub == "" || len(args) > 0 && hasWord(r.sub, args[0])) {
		if r.sub != "" {
			args = args[1:]
		}
		for len(args) > 0 && hasWord(r.options, args[0]) {
			args = args[1:]
		}
		return kindOf(args)
	}
	sub := firstArgs(name, args)
	first := ""
	if len(sub) > 0 {
		first = sub[0]
	}
	switch {
	case hasWord("bash sh zsh dash", name):
		if len(args) == 2 && (args[0] == "-c" || args[0] == "-lc") {
			return kindOfLine(args[1])
		}
		return unknown
	case hasWord("npm pnpm yarn bun", name):
		return packageKind(name, sub)
	case pythonRe.MatchString(name):
		return pythonKind(args)
	case pipRe.MatchString(name):
		name = "pip"
	case name == "node":
		if len(args) > 1 && args[0] == "--run" {
			return scriptKind(args[1])
		}
		if contains(args, "--test") {
			return works
		}
		return unknown
	case name == "php":
		if len(args) > 1 && args[0] == "artisan" && args[1] == "test" {
			return works
		}
		if len(args) > 0 && strings.Contains(args[0], "bin/") {
			return kindOf(args)
		}
		return unknown
	case hasWord("just task mise", name):
		if name == "mise" && hasWord("run r", first) {
			return scriptKind(strings.Join(sub[1:min(2, len(sub))], ""))
		}
		return scriptKind(first)
	case name == "vitest": // alone, it keeps watching
		if first == "run" || contains(args, "--run") {
			return works
		}
		return unknown
	case name == "playwright" && contains(args, "--debug") || name == "cmake" && contains(args, "-E"):
		return unknown
	case name == "gh" || name == "glab":
		if len(sub) > 1 && hasWord("list view status checks", sub[1]) {
			return lists
		}
		return unknown
	case (name == "docker" || name == "podman") && first == "compose":
		for args[0] != "compose" {
			args = args[1:]
		}
		sub = append(firstArgs("docker compose", args[1:]), "")
		if hasWord("build pull", sub[0]) {
			return works
		}
		if hasWord("ps images", sub[0]) || sub[0] == "logs" && args[len(args)-1] != "-f" && !strings.Contains(strings.Join(args, " "), "logs -f") {
			return lists
		}
		return unknown
	case hasWord(taskTools, name):
		for i, a := range sub {
			if strings.HasPrefix(name, "gradle") {
				a = a[strings.LastIndexByte(a, ':')+1:] // :server:test
			}
			subcommand := i == 0 && hasWord("nx turbo lerna", name)
			if isRisky(a) || !subcommand && (a == "run" || strings.HasSuffix(a, ":run")) {
				return unknown
			}
		}
	}
	if first == "logs" && contains(args, "-f") {
		return unknown
	}
	if subs, ok := workTools[name]; ok && (subs == "" || hasWord(subs, first)) {
		return works
	}
	if subs, ok := listTools[name]; ok && (subs == "" || hasWord(subs, first)) {
		for _, a := range args {
			if actsRe.MatchString(a) || name == "git" && a == "-c" || name == "fd" && (a == "-x" || a == "-X") || name == "tree" && a == "-o" {
				return unknown
			}
		}
		return lists
	}
	return unknown
}

// firstArgs is args without the options, up to a "--". What follows the first
// word is not always an argument: it can be the value of an option.
func firstArgs(name string, args []string) []string {
	var out []string
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		switch {
		case hasWord(optionValues[name], args[i]):
			i++
		case strings.HasPrefix(args[i], "-") || name == "cargo" && strings.HasPrefix(args[i], "+"):
		default:
			out = append(out, args[i])
		}
	}
	return out
}

// kindOfLine: a line for another shell, where every command has to be known.
func kindOfLine(line string) cmdKind {
	cmds, ok := splitCommand(line, false)
	if !ok || strings.Contains(line, "$(") {
		return unknown
	}
	best := unknown
	for _, c := range cmds {
		i := programAt(c.words)
		k := kindOf(c.words[i:])
		known := k != unknown || isQuiet(c.words) || isSetup(c.words) && (i == len(c.words) || !hasWord("source .", c.words[i]))
		if c.away || c.pipe || c.filter || !known || c.unsure(i+1) {
			return unknown
		}
		best = max(best, k)
	}
	return best
}

func scriptKind(name string) cmdKind {
	if scriptRe.MatchString(name) && !isRisky(name) {
		return works
	}
	return unknown
}

// isRisky: by its name, a task may not end or may change more than files here.
func isRisky(name string) bool {
	return endlessRe.MatchString(name) || changesRe.MatchString(name) || opensRe.MatchString(name) && !buildsRe.MatchString(name)
}

// packageKind handles npm and its relatives.
func packageKind(name string, sub []string) cmdKind {
	if len(sub) == 0 {
		if name == "yarn" { // installs
			return works
		}
		return unknown
	}
	switch first := sub[0]; {
	case first == "run" || first == "run-script":
		if len(sub) > 1 {
			return scriptKind(sub[1])
		}
		return lists // the names of the scripts
	case hasWord("install i ci add update audit dedupe rebuild prune test t tst", first):
		return works
	case hasWord("ls list ll outdated why explain view info", first):
		return lists
	case first == "workspace" && name == "yarn" && len(sub) > 2:
		return packageKind(name, sub[2:])
	case name == "npm":
		return unknown
	}
	if k := scriptKind(sub[0]); k != unknown {
		return k
	}
	return kindOf(sub) // yarn jest
}

func pythonKind(args []string) cmdKind {
	for len(args) > 0 && hasWord("-u -B -3", args[0]) {
		args = args[1:]
	}
	if len(args) < 2 {
		return unknown
	}
	switch file := baseName(args[0]); {
	case args[0] == "-m" && args[1] == "unittest":
		return works
	case args[0] == "-m" && args[1] == "coverage" && len(args) > 2 && hasWord("run report", args[2]):
		return works
	case args[0] == "-m" && hasWord("pytest pip mypy ruff tox nox pylint flake8 black isort", args[1]):
		return kindOf(args[1:])
	case file == "manage.py" && hasWord("test check", args[1]):
		return works
	case file == "setup.py" && hasWord("build test install", args[1]):
		return works
	}
	return unknown
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		p = strings.TrimSuffix(p, ext)
	}
	return p
}
