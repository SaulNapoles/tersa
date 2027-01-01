# tersa

Lower token cost in coding agents (Claude Code, Codex, Antigravity, Cursor, Gemini CLI, Copilot CLI, OpenCode): compact terminal output and, for Claude Code, a view of where the cost goes. One Go binary, no dependencies, for macOS (Intel and Apple silicon), Linux and Windows. Module: `github.com/SaulNapoles/tersa`. License: MIT. Current version: see `version` in `main.go`.

## What it does

- **Hook** (`hook.go`): `shrink` decides and shortens for every agent. In Claude Code it is a `PostToolUse` hook on `Bash|PowerShell`. When a result is ≥ `TERSA_HOOK_MIN` chars (default 6000) it returns `hookSpecificOutput.updatedToolOutput` with a compacted `stdout`/`stderr`, keeps every other field of the tool's result as is, and saves the full output with an id.
- **Agents** (`agents.go`): one entry per agent (settings file, how to edit it, hook, how to tell that it is installed). *After* the command (replace the result): Claude Code, Antigravity, Copilot CLI, OpenCode. *Before* it (change the command): Codex, Gemini CLI, Cursor, Antigravity for tests and builds (`antigravityBefore`), and Claude Code with `--wrap` (`claudeBefore`). Each one respects the user's own rules (`claudeRules`, `geminiRules`…).
- **Rewrite** (`rewrite.go`): `cd web && CI=1 npm test` becomes `cd web && CI=1 tersa-wrap npm test`. It only puts a word in front of a program; the agent's shell still reads the line. It gives up when in doubt. A test or build that ends in `| tail -40` or `| head -50` is wrapped too (`linesRead`, `tersa-wrap --tail=40`): Claude often loses the failure that way. There the output only changes if tersa has a report.
- **Which commands** (`commands.go`): `kindOf` says if a program `works` (tests, builds, installs), `lists`, or is `unknown`. Unknown ones are never wrapped.
- **Wrap** (`wrap.go`, `wrapname.go`): runs the program directly (no shell inside) and prints its output, shortened, with its exit code. It refuses `unknown` programs. `tersa-wrap` is a second name of the binary that can only do this.
- **Test reports** (`testreport.go`, `groupfail.go`): keeps the final report of the failed tests, or the totals when all passed; gives up when the output is not clearly one finished run, and never says "passed" when there is another error. Many failures are grouped by their error.
- **Whose output it is** (`origin.go`): one output can have what several programs printed. `origin` says if the command failed and if it runs more than one program; a report keeps what the others said, says that there was more, or gives up. `TestPairsOfPrograms` tries every pair of 14 kinds of output: a new kind of report needs its part in `mixedParts`.
- **Compiler and linter problems** (`problems.go`): each message once, with all its positions.
- **Lists of files** (`listing.go`): `find`, `git ls-files`, `ls -l`… with every name, by folder, up to twice the budget. If they don't fit, the structure goes first and the smallest folders are opened; `node_modules`, `.git`… stay closed. `ls -lt` is left alone: there the dates are the point. `severalFolders` turns `ls -R` and `ls -l a b` into paths.
- **Searches** (`search.go`): when the matches don't fit in 16,000 characters, all of them stay with their file and line and the text is cut; if there are too many, how many each file has. Only when `searches` (`intent.go`) says that grep, rg… made the output, and before looking for reports: a search in saved logs finds text that looks like one.
- **Documentation** (`docs.go`): `man`, `go doc`, `pydoc` and `--help` become an outline with every heading, function and option. Texts under 12,000 characters stay as they are, since the second look would cost more.
- **Git log** (`gitlog.go`): the newest commit (15 lines, and it says so when it cuts) and the others in one line each.
- **Session start** (`startup.go`): what fills the first request, from the transcript's attachments.
- **Cost** (`cost.go`, `tune.go`): `tersa cost` reads `~/.claude/projects/**/*.jsonl` (requests counted once across resumed sessions) and estimates what an earlier compaction would save; `tersa tune` sets `autoCompactWindow`. Never applied without the user running it.
- **Trees** (`tree.go`): `npm ls`, `cargo tree`, `tree` are cut by depth. `npm ls` also gets its packages counted (`npmTotals`), or nothing when a line is in doubt.
- **MCP server, optional since 0.4.0** (`tersa install --mcp`) (`mcp.go`, stdio JSON-RPC written by hand): tools `run`, `run_batch`, `show`, `outline`, all with `_meta["anthropic/alwaysLoad"] = true` so they aren't deferred behind tool search. Server `instructions` tell Claude when to use each one.
- **Digest** (`digest.go`): cleanup (ANSI, `\r` progress bars, backspaces), lossless folding of repeats, lossy folding of runs that differ only in numbers (only when over budget), then budget selection: head ~20%, tail ~30%, important lines with ±2 lines of context, gap markers `··· [lines A-B omitted] ···` (the id is only in the footer). A binary search over the line budget keeps the rendered text under `MaxChars`. Large JSON becomes a shape summary.
- **Runner** (`runner.go`, `shell.go`, `proc_*.go`): runs commands with stdin closed, stdout+stderr on one pipe (keeps order), its own process group (killed whole on timeout), `WaitDelay` so background children holding the pipe don't hang it. `cd`/`export` persist between `run` calls through state files written by an `EXIT` trap.
- **Store** (`store.go`): full outputs in the OS cache dir (`TERSA_HOME` overrides), 48 h / 300 files, ids are 8 hex chars and validated. `tersa show` stops at 12,000 characters and says on stderr how many are missing; `--all` prints everything, without line numbers.
- **Stats** (`stats.go`): `usage.log` lines `time event orig out project`; project = git root name or folder name. Old lines without project count as `(no project)`.
- **Setup** (`install.go`, `doctor.go`): `tersa install` edits `~/.claude/settings.json` preserving key order (backup `.tersa.bak`), creates `tersa-wrap` when an agent needs it, and with `--mcp` runs `claude mcp add --scope user tersa`. `tersa doctor` checks shell, cache, hooks (and when each one last ran, from the `seen-AGENT` files) and MCP.

## Decisions to keep (and why)

- **In Claude Code, PostToolUse by default; PreToolUse only with `--wrap`.** `updatedInput` changes the command that permission rules are checked against and can be denied in auto mode. So `claudeBefore` only acts in `auto` and `bypassPermissions`, and never on a program that some rule mentions.
- **Why each agent uses one way or the other** (checked against the real programs, December 2026): Codex's PostToolUse replaces the result but loses the exit code and only sees 10,000 chars already cut; Gemini CLI's AfterTool shows the text as an error; Cursor's postToolUse only changes MCP results. Antigravity (`overwriteResult`) and Copilot (`modifiedResult`) replace it, but give a long output as a path to a file: read it, or the end is lost. Antigravity also sends to the background what takes over 10 s and gives its output in a message that hooks don't see: that is why it wraps tests and builds. Cursor's contract was only read in its code: its CLI needs an account.
- **Never put the user's command inside quotes for another shell.** 0.5.0 ran `tersa wrap 'rg x'` in a new shell, where the functions and aliases of the agent's shell don't exist: exit 127. Putting `tersa-wrap` in front of the program keeps the line as it was, and names that are functions or aliases (`shellNames`) are left alone. `TestRandomLinesDoTheSame` compares both lines in every shell of the computer.
- **`tersa-wrap` exists because of "always allow".** Gemini CLI remembers it by program, and Cursor's list can too: allowing `tersa` would allow `tersa run ANYTHING`. Gemini CLI also applies its rules *after* the hook, on the new command, so a program that a rule mentions is not wrapped.
- **An agent is installed if its program or its own files are there,** never because of an empty folder, or one that another tool created.
- **`tersa stats` counts what the agent would have shown,** not the whole output: Claude Code, Codex and the others already cut long ones.
- **Say what the text is, not what it lacks.** With "lines omitted" Claude ran the tests again or opened the file to be sure; with "complete report of the failed tests" it doesn't.
- **A command that failed never "passed".** Everything that knows the exit code (wrap, MCP, Antigravity, Copilot, OpenCode) passes it to `shrink` or `Digest`. Claude Code's hook doesn't get it, so what fails after the totals must be in `importantRe`.
- **Known limit:** Claude Code sends failed commands (non-zero exit) to `PostToolUseFailure`, which can't replace output. That's why `--wrap` and `run`/`run_batch` exist. A `PostToolUseFailure` hint was tried and dropped: same cost with and without it.
- **`tersa uninstall` deletes only files that tersa names** (`deleteSaved`), when no agent uses it: `TERSA_HOME` can hold something else. `usage.log` stays.
- **No whole copy, no cut.** If the output can't be saved whole (full disk), `saveOutput` returns no id and the hook leaves it alone. Old files are deleted before the hook ends, not in a goroutine: the process dies first.
- **Hook must never break Claude Code.** On any error or doubt, print nothing and exit 0. A panic goes through `safely` (`hook.go`): otherwise Go exits with 2 and Claude Code shows Claude the stack trace. Don't rewrite when the saving is under 1,500 chars (`minSaving`), when `run_in_background` is set, for `isImage`, for commands containing `tersa:raw` or `tersa show`.
- **Don't cut what Claude asked to read** (`intent.go`): `cat`, `sed -n`, `git diff` and output already limited with `| tail` pass through the hook untouched. Cutting them causes a second read, and an extra turn costs more than the characters saved. When in doubt, leave the output alone.
- **Outputs over 30,000 chars:** the hook's `stdout` holds only the first part. Read `persistedOutputPath`, and drop `persistedOutputPath`/`persistedOutputSize` from the answer or Claude Code cuts it to a 2 KB preview.
- **Nothing that adds tokens is on by default.** The MCP tools cost about 1,000 tokens per request and didn't save money in the A/B tests. A new feature needs a real cost test (`bench/ab-long.sh`, `bench/ab.sh`) before it becomes a default.
- **A cut must be visible in a pipe.** `tersa show ID | awk …` counted a cut output and Claude gave a wrong number. So the warning goes to stderr, and the hook's note suggests `--all` to count or filter. tersa doesn't try to detect the pipe.
- **Extra turns cost more than characters:** if a cut makes Claude look again, it is the wrong cut.
- **MCP texts travel with every request:** keep tool descriptions and instructions short.
- **Benchmarks must be honest:** the baseline is Claude Code's documented limits (`claudeCodeView`), facts must exist in the raw output, and docs say where rtk or fastsh do better.
- **Success lines are never "important"** (`passRe`): test names like "should handle errors" otherwise flood the digest. Keep `importantRe` patterns specific; in Go RE2 a `(?i)` in one alternative leaks into the rest, so use `(?i:...)` groups.
- **Windows shell order:** `TERSA_SHELL`, `CLAUDE_CODE_GIT_BASH_PATH`, Git Bash next to `git.exe`, Program Files, then any `bash` not under `System32` (that one is WSL), then `pwsh`/`powershell`. In Git Bash the trap writes `pwd -W` so Go gets a Windows path. PowerShell fallback keeps the cwd but not variables.
- **Hook command on Windows** uses forward slashes (works in Git Bash and PowerShell) or plain `tersa hook` when the path has spaces.
- **Output text and docs are in English** for an international audience; every user-facing doc also has a Spanish `.es.md` twin.
- **No dependencies.** Standard library only, so the binary cross-compiles everywhere with `CGO_ENABLED=0`.

## Commands

```bash
go test ./...                 # all tests (Windows needs Git for Windows)
go test -race ./...
go vet ./... && GOOS=windows go vet ./... && GOOS=darwin go vet ./...
gofmt -l .                    # must print nothing
scripts/build.sh 0.2.1        # dist/ binaries for 6 platforms + SHA256SUMS
go build -o tersa . && ./tersa measure bench/manifest.json   # benchmark tables
bench/ab.sh                   # real cost of two tasks in Express, long outputs and a broken test (uses Claude)
bench/ab-long.sh              # real cost with long outputs, four projects (uses Claude, about $0.50)
bench/compare.sh              # live comparison with rtk (needs rtk; doesn't use Claude)
bench/ab-fail.sh              # real cost when a long command fails (uses Claude, about $0.30)
bench/agents.sh DIR "npm test" FACT…   # six real agents with a fake model (free)
TERSA_RANDOM_LINES=900 go test -run Random .   # more random command lines, to compare with and without tersa-wrap
PATH="$PATH:DIR_OF_PWSH" go test -run TestInstallPs1 .   # install.ps1 on macOS or Linux, with a portable PowerShell
bench/fastsh.py               # fastsh on the recorded outputs (Windows or Wine)
```

Try the digest on a real output: `some-command | ./tersa digest --max 4000`.

## Rules for changes

- Every change comes with a test. Run gofmt, vet (also with `GOOS=windows`) and tests before saying it's done.
- If output size or selection changes, rerun `tersa measure bench/manifest.json` and update the tables in `BENCHMARKS.md`, `BENCHMARKS.es.md` the results in both READMEs, and `COMPARISON.md` / `COMPARISON.es.md`.
- **Docs stay in sync in two languages.** When behavior, flags or install steps change, update `README.md` and `README.es.md`, `CHANGELOG.md` and `CHANGELOG.es.md`, and any other affected `X.md` / `X.es.md` pair, in the same change.
- New user-facing version: bump `version` in `main.go` and add a CHANGELOG entry in both languages (a test checks that they match). tersa follows SemVer: see "Version numbers" in `CONTRIBUTING.md`.
- Don't print secrets: saved outputs can contain them; keep files `0600` and dirs `0700`.
- Releases: tag `vX.Y.Z` and push; `.github/workflows/release.yml` builds and publishes binaries. CI (`ci.yml`) runs on Linux, macOS and Windows.

## Status and ideas

- The GitHub repository is public since December 30, 2026, and 0.7.1 is its first release, with attestations (0.7.0 was withdrawn, and GitHub doesn't let its tag be used again). `main` is protected: every change goes through a pull request, with the CI green on the three systems. Published releases can't be changed: a mistake in one needs a new version. On Windows only the CI has run it, on a real Windows machine; nobody uses it there yet. First real A/B cost test (`bench/ab.sh`, Dec 23, 2026): no savings, because Claude limits its own output with `| tail`; the MCP tools cost about 1,000 tokens per request. With `ONLY=long` (final 0.7.0, 15 runs, sonnet): 83% less, 15 of 15 answers right (before the totals of `npm ls`, 55% to 68% less and 11 of 15 right); 0.7.0 was tuned with that task. With long outputs (`bench/ab-long.sh`, 0.7.1 and rtk 1.4.0, haiku, Jan 1, 2027): 40% to 63% less than without, 18% to 42% less than rtk. Long commands that fail, with `--wrap` (`bench/ab-fail.sh`, same date and versions): 17% to 64% less than without, every answer right; with Go, the same as rtk.
- Built for Windows and run under Wine, the test suite passes except `TestMCPToolCalls`, `TestPowerShellFallback` and those of `runner_test.go`, which need a real shell: Wine has no bash and its `powershell.exe` does nothing. Only the CI can check those.
- On Windows `tersa uninstall` can't delete `tersa-wrap.exe`: it is a hard link to the program that is running. It says so instead.
- `COMPARISON.md` is the page for people who compare tools. Flask and Commander in `ab-long.sh` were measured before tuning anything for them (28% and 50% less than without) and then used to improve tersa, like Express and Go. A new claim needs a new task that nobody tuned for.
- What still costs an extra turn: a detail in the text of a long document (`go doc -all strings`), since only its outline stays.
- Ideas not started: compacting `Read` results is out of scope (Claude needs exact text to edit). Possible next steps: per-language digest rules (e.g. Jest, cargo, Gradle summaries), a `fetch` tool that digests web pages, Homebrew/Scoop packages.
