# Why tersa

[Leer en español](COMPARISON.es.md)

[rtk](https://github.com/rtk-ai/rtk), [fastsh](https://github.com/QwinkleTee/fastsh) and tersa want the same thing: that your coding agent spends fewer tokens on what commands print. This page says which tools we tested, with what, and exactly what came out.

It is written by tersa's author, so don't take it on faith: every table says which script makes it, and there is a section on [when another tool is a better choice](#when-another-tool-is-a-better-choice).

## In short

- **Sessions with long outputs cost 40% to 63% less with tersa than with nothing, and 18% to 42% less than with rtk.** Four real tasks in Claude Code, five runs each, with every answer right.
- **When a long command fails, 17% to 64% less than with nothing** (with `tersa install --wrap`). Against rtk: 58% less with `npm test`, 28% less with `tsc` and the same with `go test -v`.
- **In six agents, tersa always delivered the facts that the agent needed** from a command that fails: 13 of 13. With nothing, five of the six lose some.
- **fastsh can make outputs as short as tersa does,** but it only runs on Windows, adds its tools to every request, and lost 4 of 21 facts, against 3 with tersa `--wrap` and none with `tersa run`.
- **If nothing prints much, no tool saves anything.**

## What was tested

Everything ran on January 1, 2027, with the latest version of each program, on an Intel Mac. The exception is the test in six agents: it is from December 23, 2026, with tersa 0.6.0, and we have not repeated it.

| Tool | Version | How it works |
|---|---|---|
| **tersa** | 0.7.1 | A hook of your agent: shortens the result, or wraps known commands before they run |
| **rtk** | 1.4.0 | A hook that rewrites known commands before they run, with a filter for each one |
| **fastsh** | 2.0.3 | An MCP server for Windows with its own shell tools |
| **Nothing** | | Each agent, with the limits that it already has |

| Test | Against | What it measures | Script |
|---|---|---|---|
| Sessions with long outputs, in 4 projects | Nothing, rtk | Real cost, turns, right answers | [`ab-long.sh`](bench/ab-long.sh) |
| Sessions where a long command fails, in 3 projects | Nothing, rtk | Real cost, turns, right answers | [`ab-fail.sh`](bench/ab-fail.sh) |
| 19 commands run live | Nothing, rtk | Characters and key facts | [`compare.sh`](bench/compare.sh) |
| 12 recorded outputs | Nothing, fastsh | Characters and key facts | `tersa measure`, [`fastsh.py`](bench/fastsh.py) |
| 6 commands in 6 agents, and one that takes long in 2 | Nothing, rtk | Characters and key facts | [`agents.sh`](bench/agents.sh) |

The six agents are the real programs: Claude Code 2.1.357, Codex 0.180.0, Gemini CLI 0.74.1, OpenCode 1.19.6, Antigravity CLI 1.6.3 and Copilot CLI 1.0.129. **Key facts** are what the agent needs from an output: the failing test, the error, file and line, the totals.

## 1. What a real session costs

Claude Code (model haiku) gets the same task with each tool, installed the way its own installer does it, and reports what it cost. Average in USD · turns.

**Long outputs:** run five commands and answer five questions about them. Five runs per side.

| Task | Without | rtk | tersa | tersa vs. nothing | tersa vs. rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0112 · 6.0 | 0.0071 · 7.4 | **0.0041 · 6.0** | 63% less | 42% less |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0092 · 7.0 | 0.0061 · 7.0 | **0.0050 · 7.4** | 46% less | 18% less |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0090 · 6.0 | 0.0084 · 8.0 | **0.0054 · 6.0** | 40% less | 36% less |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0105 · 6.0 | 0.0070 · 7.8 | **0.0043 · 6.0** | 59% less | 39% less |

- **What costs is looking again.** With rtk, Claude ran one to three more commands in every run to find something that rtk had left out: a file name, an exact size, whether a folder exists. With tersa it happened only in Go. There Claude had to search for the file of a test, as it also did with nothing, and in three of five runs it read again what `strings.Cut` returns: the outline that tersa makes of `go doc` doesn't say it. In the other two it answered that from memory, and said so.
- **Which task is fair.** Commander's commands and questions were written before seeing what any tool did with them, and it was measured before changing anything for it: 0.0101 without, 0.0068 with rtk and 0.0050 with tersa (50% and 26% less). Then we fixed what Claude had looked up again, and the table shows the current version. The other three projects had already been used to improve tersa.

**A long command that fails:** say which test fails, where and why; in Zod, which files a renamed field broke and which errors have another cause. 5 runs per side; the last figure is how many answers were right.

| Task | Without | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0028 · 4.4 · 5/5 | 0.0024 · 3.2 · 2/5 | 0.0024 · 3.2 · 1/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0026 · 3.8 · 5/5 | **0.0010 · 2.0 · 5/5** | 0.0026 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0041 · 4.8 · 5/5 | 0.0047 · 5.6 · 5/5 | 0.0045 · 4.6 · 5/5 | **0.0034 · 3.6 · 5/5** |

- **With `--wrap`, the command ran only once in all 15 runs.** Without tools Claude ran it 32 times, whole or in part, and 25 with rtk, because the first time it didn't see what it needed.
- **Without help, it sometimes doesn't find the failure.** Claude Code cuts a failed command to 10,000 characters, and what comes after the first 30,000 never arrives. In Express the error was there. rtk leaves `npm test` as it is, and the hook can't act, so in the first three columns Claude read exactly the same text: 8 of those 15 answers were right, and how they are spread is chance. In the other 7 it gave up, named another test, or swapped the expected value and the real one. Giving up is cheaper, which lowers those averages.
- **A hook that acts after the command can't fix that:** Claude Code doesn't let it replace the output of a command that failed, and that is why `--wrap` exists. The hook acted in only one of these 15 runs, in Zod, because Claude ended its line with `; echo "EXIT:$?"`. Any other difference between "Without" and "tersa" is chance.
- **With Go, rtk and tersa are equal:** both leave the failure in under 300 characters. In an earlier batch, with almost the same version of tersa, rtk was the cheaper one by the same difference.
- **In Zod both tersa columns get the same text.** What changes is how much code Claude read afterwards to explain the errors.

## 2. In six agents

Measured with tersa 0.6.0 on December 23, 2026. The real programs run each command against a simulated model that records what it receives, so it is free and needs no account. Total of four commands that fail: `go test -v` and `go test` in Cobra, `npm test` in Express and `tsc` in Zod. Characters · key facts:

| Agent | Without | rtk | tersa |
|---|---:|---:|---:|
| Claude Code (`--wrap`) | 37,261 · 8/13 | 20,524 · 11/13 | **5,612 · 13/13** |
| Codex | 37,513 · 10/13 | 20,696 · 13/13 | **5,983 · 13/13** |
| Gemini CLI | 112,583 · 10/13 | 64,697 · 13/13 | **6,365 · 13/13** |
| OpenCode | 129,977 · 13/13 | 71,875 · 13/13 | **5,621 · 13/13** |
| Antigravity | 40,293 · 10/13 | 22,332 · 13/13 | **7,606 · 13/13** |
| Copilot CLI | 10,307 · 5/13 | 2,584 · 8/13 | **5,724 · 13/13** |

- **With Go, rtk is a little shorter** and keeps the same. It leaves `npm test` and `tsc` nearly as they are: the difference is there.
- **With nothing, Claude Code, Codex, Gemini CLI, Antigravity and Copilot CLI lose facts,** because they cut the output just where the error was. OpenCode delivers them all, but in up to 129,977 characters.
- Without `--wrap`, tersa changes none of this in Claude Code: it doesn't let a hook touch the output of a command that failed.

**Commands that take long.** Antigravity sends to the background what takes over 10 seconds, and Copilot CLI over 30 unless the model asks to wait longer. They give the output later in another way. With a `make` that prints a failed `go test -v` after that time:

| Agent | Takes | Without | rtk | tersa |
|---|---:|---:|---:|---:|
| Antigravity | 14 s | 11,252 · 0/3 | 3,159 · 0/3 | **1,445 · 3/3** |
| Copilot CLI | 34 s | 1,334 · 0/3 | 2,295 · 0/3 | **624 · 3/3** |

Here rtk only sees `make`. If the agent runs `go test` itself, rtk keeps the failure too.

Command by command: [BENCHMARKS.md](BENCHMARKS.md#7-other-agents).

## 3. What survives the cut

A short output is useless if the error is gone: the agent runs the command again, and an extra turn costs more than the characters saved.

**Against rtk**, 19 commands run live on copies of Express, Cobra and Zod:

| | Without | rtk | tersa | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| Characters Claude reads | 203,359 | 125,826 | 125,994 | 84,932 | 78,258 |
| Key facts kept, of 47 | 37 | 34 | 37 | 44 | 47 |

Command by command, and where rtk is shorter: [BENCHMARKS.md](BENCHMARKS.md#3-side-by-side-with-rtk).

**Against fastsh**, 12 recorded outputs. fastsh runs on Windows only, so a small program prints the recorded text and fastsh shortens it, under Wine:

| | Without | fastsh, as installed | fastsh `compact`, 8,000 bytes | fastsh `compact`, 4,000 bytes | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|---:|
| Characters | 96,757 | 147,846 | 58,564 | 32,700 | 33,722 | 33,353 |
| Key facts, of 21 | 8 | 17 | 17 | 17 | 18 | 21 |

With `compact` and a 4,000-byte limit, fastsh is as short as tersa. What it loses is the name of the failing test in Express, the totals and one warning in a long log. With pytest it is as good as tersa, and in that log it does better than `--wrap`, which never touches your own programs. Output by output: [BENCHMARKS.md](BENCHMARKS.md#8-fastsh-on-the-recorded-outputs).

## 4. What each one adds to every request

Whatever a tool adds to the prompt is paid in every request, also when it shortens nothing.

| | Added to every request |
|---|---:|
| tersa | 0 |
| rtk | about 115 tokens (its `RTK.md`) |
| fastsh | about 725 tokens (its own figure, for its three tools) |

## 5. Differences that a number doesn't show

| | rtk | fastsh | tersa |
|---|---|---|---|
| Systems | macOS, Linux, Windows | Windows | macOS, Linux, Windows |
| Agents | 18 | 24 | 7 |
| Which commands it shortens | The ones it has a filter for, 100+ | Any that go through its tools | Any where the agent lets a hook change the result; in Codex, Gemini CLI and Cursor, tests, builds, installs and lists |
| In Claude Code, the command you approve is the one that runs | No, it runs `rtk …` | No, it goes through its own MCP tools | Yes (not with `--wrap`) |
| Text the agent asked to read (`cat`, `sed -n`, `git diff`) | Shortens `git diff` | Cut at its size limit | Left as it is |
| Compiler errors (`tsc`, 181 in Zod) | All of them, plus a count by code | Cut at its size limit | Each message once, with its places |
| Many tests that fail at once | One by one | Start and end | Grouped by error |
| The full output is kept | Yes | Yes | Yes, 48 hours |
| Shows where the rest of your bill goes | What it saved | — | Yes, `tersa cost` (Claude Code) |
| License | Apache-2.0, some parts BUSL-1.1 | MIT | MIT |

**Shells.** A command wrapped by tersa gave the same output and exit code as without it in zsh, bash, sh, dash, ksh and tcsh, and Ctrl-C stops it. fish and nushell were not tested.

## When another tool is a better choice

- **You use Windows and wait a lot for the shell: fastsh.** It replaces the shell with its own fast commands; its author measured 31% less time on batch jobs. tersa makes nothing faster.
- **You use an agent that tersa doesn't support**, such as Windsurf, Cline or Kilo Code: rtk or fastsh.
- **Most of your commands are short** (`git status`, `eslint`, `ls`): rtk shortens those too. tersa leaves anything under 6,000 characters alone (12,000 in documentation), except reports of failed tests and compiler errors.
- **You mostly run Go tests:** rtk's report is a few characters shorter than tersa's, with the same facts.
- **You want more than command output:** rtk has a proxy and "pipelines" that also shorten other tools and send large reads to a cheaper model. We have not measured them.

## What these tests don't prove

- **They are not your average day.** They force long outputs. In a task where Claude limited its own output with `| tail`, [no tool saved anything](BENCHMARKS.md#4-real-ab-test-in-claude-code), and [JetBrains](https://blog.jetbrains.com/ai/2026/07/rtk-claude-code-token-savings/) found no savings with an older rtk (0.43) in 80 real tasks. Command output is often a small part of a long session: `tersa cost` tells you yours.
- **They are small.** Five or six runs per side give a direction, not an exact figure.
- **We chose the commands and the facts.** They are in [`bench/`](bench); suggest others in an issue.
- **One model and one computer.** Real cost was only measured in Claude Code with haiku. In the other five agents we measured size and facts, not cost.
- **Not tested:** Cursor, whose CLI needs an account (tersa's hook was only checked against its code); the desktop apps of Cursor and Antigravity; and a real Windows computer. fastsh was measured under Wine, only by size and facts: its cost and its speed on Windows were not.

## Repeat them

```bash
bench/ab-long.sh 5                 # real cost, long outputs (about $0.50 of your plan)
bench/ab-fail.sh 5                 # real cost, commands that fail (about $0.30)
bench/compare.sh                   # against rtk, no model needed
bench/agents.sh FOLDER "npm test"  # the six agents, no account needed
tersa measure bench/manifest.json  # the 12 recorded outputs
python bench/fastsh.py …           # fastsh with those outputs, on Windows or Wine
```
