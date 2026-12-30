# Contributing to tersa

[Leer en español](CONTRIBUTING.es.md)

Thanks for helping. Issues and pull requests are welcome in English or Spanish.

## Build and test

You need Go 1.22 or later.

```bash
go test ./...          # unit tests (on Windows they need Git for Windows)
go vet ./...
gofmt -l .             # must print nothing
go build -o tersa .    # local binary
scripts/build.sh       # release binaries for every platform into dist/
```

Try a change against real outputs:

```bash
some-command | ./tersa digest --max 4000
./tersa measure bench/manifest.json   # the benchmark in BENCHMARKS.md
```

## Where things live

| File | What it does |
|---|---|
| `digest.go` | Output compaction: cleanup, folding, budget selection, JSON summary |
| `runner.go` | Runs commands, keeps `cd`/`export` between calls, batches |
| `shell.go` | Picks the shell on each OS |
| `proc_unix.go`, `proc_windows.go` | Process groups and killing on timeout |
| `hook.go` | When and how a command's result is shortened (`shrink`), and the Claude Code `PostToolUse` hook |
| `agents.go` | Every agent: its settings file, how to edit it and its hook |
| `commands.go` | Which programs are known: tests, builds, installs and listings |
| `rewrite.go` | Puts `tersa-wrap` in front of those programs in a command line |
| `wrap.go`, `wrapname.go` | `tersa wrap` and its second name `tersa-wrap`: running a command and shortening it |
| `testreport.go`, `groupfail.go` | Keep the final report of tests that failed, grouped by error when there are many |
| `origin.go` | Whose output it is: whether the command failed, and whether several programs printed it |
| `problems.go` | Compiler and linter problems: each message once, with its places |
| `mcp.go` | MCP server (JSON-RPC over stdio) and tool definitions |
| `store.go` | Saved full outputs and `show` |
| `outline.go` | File and folder maps |
| `install.go`, `doctor.go` | Setup in each agent and the health check |
| `stats.go` | `tersa stats`: totals and savings per project |
| `intent.go` | What a command's output is for: noise, search or content |
| `group.go` | Grouping by file and folder, runs of passing tests |
| `listing.go`, `gitlog.go` | Long lists of files (`find`, `ls -l`), and `git log` with one line per commit |
| `search.go`, `docs.go` | Searches with many matches, and long documentation as an outline |
| `tree.go` | Trees (`npm ls`, `cargo tree`): keeps the first levels |
| `cost.go`, `startup.go`, `tune.go` | `tersa cost`, what fills the start of a session, and `tersa tune` |
| `measure.go`, `compare.go` | Benchmark helpers |

## Good first contributions

- **A language for `outline`:** add a line to `init()` in `outline.go` with its file extensions and regular expressions, plus a case in `outline_test.go`.
- **A pattern the digest should keep:** add it to `importantRe` in `digest.go`, plus a test in `digest_test.go` with a real output that shows the problem. Keep patterns specific: a pattern that matches passing tests makes every output longer.
- **Try what we couldn't:** Cursor (its CLI needs an account), the desktop apps of Antigravity and Cursor, and any agent on Windows. Run `tersa install --agent NAME`, work a little, and tell us in an issue what `tersa doctor` says, with the agent's version.
- **A command that isn't shortened:** add its program to `commands.go`, plus a case in `TestKindOf` (`rewrite_test.go`). Only programs that end on their own and change nothing outside the project.
- **A new agent:** add an entry to `agentList()` in `agents.go`, plus a case in `agents_test.go`, and run it with `bench/agents.sh`: documentation is often wrong about details.
- **A corpus sample:** add a real output to `bench/corpus/` and its key facts to `bench/manifest.json`. Remove anything private first.

## Pull requests

- One change per pull request, with a test.
- Run `gofmt`, `go vet` and `go test` before pushing; CI runs them on Linux, macOS and Windows.
- If a change affects output size, include the before and after of `tersa measure bench/manifest.json`.
- Describe what the agent will see differently.

## Version numbers

tersa follows [Semantic Versioning](https://semver.org): `MAJOR.MINOR.PATCH`.

- **Major:** something stops working for people who already use tersa, such as a command or an option that is removed or changes its meaning.
- **Minor:** new features that break nothing.
- **Patch:** fixes.

While the major number is 0, anything can change between versions. Read the [changelog](CHANGELOG.md) before you update.

The number is in `version` (`main.go`) and must be the last entry of both changelogs; a test checks it.

## Releases

Maintainers tag a version (`git tag v0.5.0 && git push --tags`). The release workflow checks that the tag is the version in `main.go`, runs the tests on the three systems, builds every platform and publishes the binaries with `SHA256SUMS` and an attestation for each file. On GitHub's free plan, attestations need the repository to be public.
