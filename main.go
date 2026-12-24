// tersa: compact shell output for coding agents on macOS, Linux and Windows.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var version = "0.6.0" // overridden at release time with -ldflags "-X main.version=..."

const usage = `tersa %s · compact terminal output for coding agents

Usage:
  tersa install [--agent NAMES] [--dry-run]    set up the agents found here, or
                                   the ones named: claude, codex, antigravity,
                                   cursor, gemini, copilot, opencode, all
                [--wrap | --no-wrap] [--mcp | --no-mcp] [--no-hook]
                [--allow-readonly]                          Claude Code only
  tersa uninstall [--agent NAMES] [--dry-run]
  tersa doctor                     check that everything is wired up
  tersa cost [--days N] [--project NAME]   where your sessions' cost goes
  tersa tune [--window 200k] [--undo] [--dry-run]   compact conversations earlier
  tersa stats [--project NAME]     savings in total and per project
  tersa run [--max N] -- command   run a command and print the compact output
  tersa digest [--max N] < file    compact any text from stdin
  tersa show ID [-l A-B] [-g regex] [-C n]
  tersa outline PATH [--depth N]
  tersa mcp                        MCP server (started by Claude Code)
  tersa hook [AGENT]               the hook (started by the agent)
  tersa wrap PROGRAM ARGS…         run a test, build or listing for an agent:
                                   same exit code, less output (tersa-wrap is
                                   the same, for permission rules)
  tersa version
`

func main() {
	if calledAsWrap(os.Args[0]) {
		os.Exit(wrapCommand(os.Args[1:]))
	}
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, usage, version)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "mcp":
		if err := serveMCP(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "hook":
		id := ""
		if len(args) > 0 {
			id = args[0]
		}
		runHook(id, os.Stdin, os.Stdout)
	case "wrap":
		if len(args) == 0 {
			fail("usage: tersa wrap PROGRAM [ARGUMENTS]")
		}
		os.Exit(wrapCommand(args))
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		max := fs.Int("max", 0, "output budget in characters (default 6000, more for searches and file contents)")
		timeout := fs.Int("timeout", 120, "timeout in seconds")
		fs.Parse(args)
		line := strings.Join(fs.Args(), " ")
		if fs.NArg() > 1 { // the shell that called us already took the quotes away
			line = joinArgs(fs.Args())
		}
		if line == "" {
			fail("missing command")
		}
		s := NewSession("")
		defer s.Close()
		r := s.Run(line, "", time.Duration(*timeout)*time.Second, false)
		if *max <= 0 {
			*max = intentBudget(line, 6000)
		}
		text := Format(r, *max, false)
		if i := strings.LastIndex(text, "full output: show id="); i >= 0 { // no MCP here: say the command
			text = text[:i] + strings.Replace(text[i:], "show id=", selfCommand()+" show ", 1)
		}
		fmt.Println(text)
		os.Exit(r.Exit & 0xff)
	case "digest":
		fs := flag.NewFlagSet("digest", flag.ExitOnError)
		max := fs.Int("max", 6000, "output budget in characters")
		fs.Parse(args)
		data, _ := io.ReadAll(bufio.NewReader(os.Stdin))
		d := Digest(data, DigestOptions{MaxChars: *max})
		fmt.Println(d.Text)
		fmt.Fprintf(os.Stderr, "[tersa: %d→%d chars]\n", d.OrigChars, d.OutChars)
	case "show":
		if len(args) < 1 {
			fail("usage: tersa show ID [-l A-B] [-g regex] [-C n]")
		}
		fs := flag.NewFlagSet("show", flag.ExitOnError)
		lines := fs.String("l", "", "line range A-B")
		grep := fs.String("g", "", "regexp")
		ctx := fs.Int("C", 2, "contexto")
		max := fs.Int("max", 12000, "output budget in characters")
		fs.Parse(args[1:])
		out, err := Show(ShowOptions{ID: args[0], Lines: *lines, Grep: *grep, Context: *ctx, MaxChars: *max})
		if err != nil {
			fail(err.Error())
		}
		fmt.Println(out)
	case "outline":
		fs := flag.NewFlagSet("outline", flag.ExitOnError)
		depth := fs.Int("depth", 3, "directory depth")
		max := fs.Int("max", 8000, "output budget in characters")
		fs.Parse(reorder(args))
		p := "."
		if fs.NArg() > 0 {
			p = fs.Arg(0)
		}
		out, err := Outline(p, *max, *depth)
		if err != nil {
			fail(err.Error())
		}
		fmt.Println(out)
	case "install", "uninstall":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		var o installOpts
		fs.StringVar(&o.Agent, "agent", "", "agents to set up, separated by commas, or all (default: the ones found)")
		fs.BoolVar(&o.DryRun, "dry-run", false, "only show what would change")
		fs.BoolVar(&o.NoHook, "no-hook", false, "skip the Bash hook")
		fs.BoolVar(&o.NoMCP, "no-mcp", false, "remove the MCP server")
		fs.BoolVar(&o.MCP, "mcp", false, "also register the MCP server (adds about 1,000 tokens to every request)")
		fs.BoolVar(&o.Wrap, "wrap", false, "also wrap long tests and builds before they run, so failed ones are shortened too")
		fs.BoolVar(&o.NoWrap, "no-wrap", false, "remove what --wrap added")
		fs.BoolVar(&o.AllowRO, "allow-readonly", false, "allow show and outline without asking")
		fs.Parse(args)
		o.Remove = cmd == "uninstall"
		if o.MCP && o.NoMCP {
			fail("use --mcp or --no-mcp, not both")
		}
		if o.Wrap && (o.NoWrap || o.NoHook) {
			fail("--wrap doesn't go with --no-wrap or --no-hook")
		}
		if err := install(o); err != nil {
			fail(err.Error())
		}
	case "doctor":
		if doctor() > 0 {
			os.Exit(1)
		}
	case "cost":
		fs := flag.NewFlagSet("cost", flag.ExitOnError)
		days := fs.Int("days", 30, "how far back to look")
		project := fs.String("project", "", "only projects whose folder contains this")
		fs.Parse(args)
		sessions, err := loadSessions(filepath.Join(claudeDir(), "projects"), *project, time.Now().AddDate(0, 0, -*days))
		if err != nil {
			fail(err.Error())
		}
		fmt.Print(formatCost(analyze(sessions), *days))
	case "tune":
		fs := flag.NewFlagSet("tune", flag.ExitOnError)
		size := fs.String("window", "200k", "compact when the conversation reaches this size")
		undo := fs.Bool("undo", false, "go back to Claude Code's default")
		dry := fs.Bool("dry-run", false, "only show what would change")
		fs.Parse(args)
		window, err := parseWindow(*size)
		if err != nil {
			fail(err.Error())
		}
		if *undo {
			window = 0
		}
		if err := tune(window, *dry); err != nil {
			fail(err.Error())
		}
	case "stats":
		fs := flag.NewFlagSet("stats", flag.ExitOnError)
		project := fs.String("project", "", "show only this project")
		fs.Parse(args)
		collectUsage()
		data, err := os.ReadFile(usageFile())
		if err != nil {
			fmt.Println("No data yet.")
			return
		}
		fmt.Print(formatStats(parseStats(data), *project))
	case "measure": // benchmark helper, see BENCHMARKS.md
		if len(args) < 1 {
			fail("usage: tersa measure manifest.json")
		}
		os.Setenv("TERSA_NO_STATS", "1")
		if err := runMeasure(args[0]); err != nil {
			fail(err.Error())
		}
		fmt.Println()
		if err := runSessionModel(args[0]); err != nil {
			fail(err.Error())
		}
	case "compare": // live comparison with rtk, see BENCHMARKS.md
		if len(args) < 2 {
			fail("usage: tersa compare compare.json REPO")
		}
		os.Setenv("TERSA_NO_STATS", "1")
		if err := runCompare(args[0], args[1]); err != nil {
			fail(err.Error())
		}
	case "version", "--version", "-v":
		fmt.Println("tersa", version)
	default:
		fmt.Fprintf(os.Stderr, usage, version)
		os.Exit(2)
	}
}

// reorder lets flags come after the positional argument (tersa outline src --depth 2).
func reorder(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			flags = append(flags, args[i])
			if !strings.Contains(args[i], "=") && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			pos = append(pos, args[i])
		}
	}
	return append(flags, pos...)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "tersa:", msg)
	os.Exit(1)
}

func pct(a, b int) float64 {
	if a == 0 {
		return 0
	}
	return 100 * float64(a-b) / float64(a)
}
