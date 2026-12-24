# tersa

<p align="center"><img src="assets/banner.svg" alt="tersa turns a long output into a short one" width="640"></p>

[![ci](https://github.com/SaulNapoles/tersa/actions/workflows/ci.yml/badge.svg)](https://github.com/SaulNapoles/tersa/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Lower token cost in coding agents.** tersa shortens long terminal output before the agent reads it, keeping the errors, the summary and the lines that matter. It adds nothing to your requests, and in Claude Code it also shows you where the rest of your cost goes and how to cut it.

Works with **Claude Code, Codex, Antigravity, Cursor, Gemini CLI, Copilot CLI** and **OpenCode**.

On **macOS** (Intel and Apple silicon), **Linux** and **Windows**. One binary, no dependencies.

[Leer en español](README.es.md) · [Why tersa: tests against rtk and fastsh](COMPARISON.md)

What Claude reads when a test run fails with 71,000 characters of output, alone and with `tersa install --wrap`:

```
Claude Code alone: 10,040 characters        With tersa: 481 characters
-----------------------------------------   ---------------------------------------------
first 5,000 characters of passing tests     Complete report of the failed tests (the 1964
... [20000 characters truncated] ...        lines before it are the run itself):
5,000 more characters of passing tests        1289 passing (2s)
                                              1 failing
(the failing test and the summary are at      1) config
the end, and never arrive)                         .enabled()
                                                     should default to false:
                                                  AssertionError [ERR_ASSERTION]: Expected …
                                                  at Context.<anonymous> (test/config.js:175:14)
```

## Why

Every character a command prints goes into the agent's context and is sent again on every later turn. A `git log`, a listing or a passing test run can add up to 30,000 characters that Claude never needed, and a long failing run loses its end, which is where the error is. Each separate tool call is also a full round trip where the whole conversation is re-read.

| | What it does | Effect |
|---|---|---|
| **Hook** | Shortens long command results before the agent sees them: strips colors and progress bars, folds repeated and near-identical lines, keeps the head, the tail and every error, warning, stack frame and `file:line`. Groups search results by file and keeps every match, with less text if there are many. Of a long list of files it keeps every name, by folder, or closes the biggest folders and says how many files they have; of long documentation (`man`, `go doc`, `--help`), an outline with its functions and options. When tests fail, it keeps the complete report of the failures; when a compiler or a linter finds problems, each message once with every place where it happens. Leaves alone what the agent asked to read (`cat`, `sed -n`, `git diff`). | Works with the way the agent already works. Adds no tokens. |
| **`tersa cost`** (Claude Code) | Reads your local transcripts and shows what you pay for: re-reading the conversation, tool results, what Claude writes, and what fills the start of each session. | You see what is worth changing. |
| **`tersa tune`** (Claude Code) | Makes Claude Code compact the conversation earlier (its own `autoCompactWindow` setting). | Long sessions cost less. |

Optional tools for Claude Code, with `tersa install --mcp`. They add about 1,000 tokens to every request, so they are off by default:

| | What it does | Effect |
|---|---|---|
| **`run`** | Runs a command and returns the same compact output, also when the command fails. | Test and build failures stay short and complete. |
| **`run_batch`** | Runs several independent commands in one call (in parallel or in order) with a shared output budget. | Fewer round trips. |
| **`show`** | Reads lines or regex matches from a saved full output. | No need to re-run a command to see what was cut. |
| **`outline`** | Map of a file (functions, classes, headings with line numbers) or a folder (tree with counts, skipping `node_modules`, `.git`, `build`…). | Claude reads only the lines it needs. |

Large JSON is summarized as its shape: keys, types, array sizes and sample values.

## Results

**Real cost in Claude Code** when long outputs reach Claude: five commands and five questions, five runs per side, model haiku, rtk 1.4.0. Cost in USD · turns.

| Task | Without | rtk | tersa | tersa vs. nothing | tersa vs. rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0110 · 6.0 | 0.0073 · 7.8 | **0.0041 · 6.2** | 63% less | 43% less |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0102 · 6.0 | 0.0060 · 7.2 | **0.0053 · 6.6** | 48% less | 13% less |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0089 · 6.2 | 0.0083 · 8.0 | **0.0054 · 6.0** | 40% less | 35% less |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0101 · 6.0 | 0.0072 · 8.4 | **0.0046 · 6.0** | 55% less | 36% less |

**When a long command fails**, five runs per side. The last figure is how many answers were right. `--wrap` is an option of `tersa install`.

| Task | Without | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0026 · 3.4 · 4/5 | 0.0025 · 3.2 · 3/5 | 0.0026 · 3.4 · 4/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0027 · 4.0 · 5/5 | 0.0012 · 2.4 · 5/5 | 0.0029 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0049 · 4.2 · 5/5 | 0.0059 · 4.8 · 5/5 | **0.0032 · 4.2 · 5/5** | 0.0043 · 4.4 · 5/5 |

When Claude limits the output itself, as it often does, there is nothing to shorten and [the cost doesn't go down](BENCHMARKS.md#4-real-ab-test-in-claude-code) with any tool.

**Output size.** 12 real command outputs (npm, mocha, pytest, go, git, find, ls):

| | Characters Claude reads | Key facts kept |
|---|---:|---:|
| Without tersa (Claude Code's own limits) | 96,757 | 8 of 21 |
| Hook | 52,185 (46% less) | 10 of 21 |
| Hook and `--wrap` | 33,344 (66% less) | 18 of 21 |
| `run` | 33,293 (66% less) | 21 of 21 |

How it was measured, and what it doesn't prove: [Why tersa](COMPARISON.md) and [BENCHMARKS.md](BENCHMARKS.md).

## Where it works

| Agent | How | Failed commands | Tested with |
|---|---|---|---|
| **Claude Code**: terminal, **Code** tab of the desktop app, VS Code and JetBrains | Shortens the result after the command runs | With `--wrap` | The real program, with real cost |
| **Codex** | Wraps long test, build, install and listing commands before they run | Yes | The real program, with a simulated model |
| **Gemini CLI** | Same as Codex | Yes | The real program, with a simulated model |
| **OpenCode** | Shortens the result after the command runs | Yes | The real program, with a simulated model |
| **Antigravity** | Shortens the result after the command runs, and wraps tests and builds before | Yes | The real CLI, with a simulated model. Not the desktop app |
| **Copilot CLI** | Shortens the result after the command runs | Yes | The real program, with a simulated model |
| **Cursor** | Wraps, like Codex | Yes | Only its code: running it needs an account |

The first time OpenCode finds a plugin, from tersa or anyone else, it downloads some packages: on a slow connection that start can take minutes.

A wrapped command keeps your line: `cd web && npm test` runs as `cd web && tersa-wrap npm test`. The agent's own shell still reads it, with the same folder, variables and exit code. tersa only wraps programs it knows, and never one with a redirection to a file, a pipe (except `| tail -40` or `| head -50`, where it only puts the report of the failures in place of those lines), a command inside another, or a name that is a function or an alias of your shell. We checked it in zsh, bash, sh, dash, ksh and tcsh; not in fish or nushell.

It works where the agent runs on your own computer, not in cloud sessions. For an agent that is not on the list, you can write in its rules file: *run tests and builds with `tersa run -- COMMAND`*.

## Install

You need at least one of the agents above.

**macOS and Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.ps1 | iex
```

**With Go** (1.22 or later)

```bash
go install github.com/SaulNapoles/tersa@latest
tersa install
```

The installer downloads the binary for your system from the latest release, checks its SHA-256, puts it in `~/.local/bin` (or `%LOCALAPPDATA%\Programs\tersa` on Windows), and then runs `tersa install`, which adds the hook to each agent it finds. If one of them needs commands to be wrapped, it also creates `tersa-wrap` next to it: the same program under a name that can do nothing else. It keeps the rest of your settings and leaves a backup next to each file it changes (`….tersa.bak`).

To see what would change before touching anything:

```bash
curl -fsSL https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.sh | sh -s -- --dry-run
```

Prefer to do it by hand? Download the binary for your system from [Releases](https://github.com/SaulNapoles/tersa/releases), put it somewhere in your `PATH`, and run `tersa install`.

### Check that it's connected

```bash
tersa doctor
```

Then restart your agent. After some work, `tersa doctor` also says when each agent last called tersa. In Claude Code, `/hooks` shows the hook. **Codex** ignores new hooks until you trust them: open it, type `/hooks` and trust tersa.

### Options

```bash
tersa install --agent codex,cursor   # only these agents (or: --agent all)
tersa install --wrap             # Claude Code: also shorten tests and builds that fail
tersa install --no-wrap          # undo that
tersa install --mcp              # Claude Code: also the MCP tools (about 1,000 tokens per request)
tersa install --no-mcp           # remove the MCP tools and keep the hook
tersa install --mcp --no-hook    # only the MCP tools
tersa install --allow-readonly   # with --mcp: let Claude use show and outline without asking
tersa install --dry-run          # print the changes and stop
```

On Windows, pass options through an environment variable: `$env:TERSA_INSTALL_ARGS="--mcp"` before running the installer.

## Use

Nothing to do: the hook works on its own. If you added the MCP server, it tells Claude when to use each tool.

From your terminal:

```bash
tersa cost                        # where the cost of your sessions goes
tersa tune --window 200k          # compact conversations earlier (undo: tersa tune --undo)
tersa stats                       # savings in total and per project
tersa stats --project webshop     # savings in one project
tersa run -- npm test             # see what Claude would see
some-command | tersa digest       # compact any text
tersa show 1a2b3c4d -l 120-200    # read part of a saved output
tersa show 1a2b3c4d -g "Error"    # search a saved output
tersa outline src/                # map of a folder
```

### Where your cost goes

Every request sends the whole conversation again, so in long sessions most of the cost is re-reading, not terminal output. `tersa cost` measures it from the transcripts that Claude Code keeps on your computer; nothing is sent anywhere.

```
   59.8%  re-reading the conversation: 283k tokens per request on average, 62k of them before you type anything
   25.6%  adding to it (12.3% is writing it all again after a long break)
   14.6%  what Claude writes

Estimated cost if Claude Code compacted the conversation earlier, against its default (about 400k):
  at 300k  -10%
  at 200k  -15%
  at 150k  -1%
```

These figures come from one person's long sessions. The savings are an **estimate**, not a measurement: the same requests replayed with an earlier compaction, counting the summary and five extra requests to look at things again. Compacting replaces older messages with a summary, so Claude can forget details. Nothing changes until you run `tersa tune`; between unrelated tasks, `/clear` is better.

### Savings per project

`tersa stats` shows the total for your machine and one line per project, with the most savings first. A project is the git repository a command ran in (or its folder, outside a repository). There is nothing to install per project: one install covers all of them. Savings are counted against what the agent would have shown, not against the whole output: Claude Code, Codex and others already cut very long ones.

```
Total: 2 outputs · 78850 → 3027 chars (96% smaller) · ≈ 18955 tokens saved

By project:
  express  1 output · 45795 → 1470 chars (97% smaller) · ≈ 11081 tokens saved
  pyt      1 output · 33055 → 1557 chars (95% smaller) · ≈ 7874 tokens saved
```

Savings recorded before version 0.2.1 count in the total under `(no project)`.

### Configuration

| Setting | Default | What it does |
|---|---|---|
| `TERSA_HOOK_MIN` | `6000` | Shorter outputs (characters) never lose lines; only colors, progress bars and repeated paths are removed. |
| `TERSA_HOOK_MAX` | `4000` | Size of a compacted output. Searches: at least 16,000. |
| `TERSA_DISABLE_HOOK` | unset | Set to `1` to turn the hook off. |
| `TERSA_WRAP` | unset | `never`: don't wrap commands before they run, in any agent. `always`: with `--wrap`, do it in every permission mode of Claude Code. |
| `TERSA_SHELL` | auto | Shell for `run`/`run_batch`. Default: bash on macOS/Linux, Git Bash on Windows, PowerShell if Git Bash is missing. |
| `TERSA_HOME` | OS cache folder | Where saved outputs and stats live. |
| `# tersa:raw` | | Put this comment in a command to get its output untouched. |

Saved outputs live in your OS cache folder (`~/Library/Caches/tersa` on macOS, `~/.cache/tersa` on Linux, `%LOCALAPPDATA%\tersa` on Windows) and are deleted after 48 hours.

### Permissions

- **The hook in Claude Code, Copilot CLI and OpenCode** acts after the command ran, so the command you approve is the one that runs, and your permission rules and the sandbox work as always.
- **`--wrap` in Claude Code** changes the command, and Claude Code checks its rules against the new text. So tersa only does it in the modes that don't ask for each command (`auto` and `bypassPermissions`), and never with a program that one of your rules mentions, such as `Bash(npm install *)`. In `auto` mode Claude Code can still reject a changed command once; Claude then repeats it.
- **Codex, Gemini CLI, Cursor and Antigravity** also get the changed command, and a program that one of your rules there mentions is not wrapped. In the last three, if you allow programs one by one, such as `npm`, allow `tersa-wrap` too and tersa will wrap them. Rules given on the command line (`--disallowedTools`) can't be seen by a hook: put them in the settings file.
- **`tersa-wrap`** only runs the tests, builds, installs and listings on tersa's list, so "always allow" for it doesn't allow `tersa run`. It is not a security barrier: a test or a build can run any code of your project.
- **MCP tools:** `show` and `outline` only read. `run` and `run_batch` execute commands, so Claude Code asks first. Allowing `mcp__tersa__run` permanently is like allowing any shell command.

## Uninstall

```bash
tersa uninstall
```

This removes the hooks and `tersa-wrap`. Then delete the binary (`~/.local/bin/tersa`, or the whole folder `%LOCALAPPDATA%\Programs\tersa` on Windows, where `tersa-wrap.exe` stays until then) and the cache folder listed above.

## How it compares

| | [rtk](https://github.com/rtk-ai/rtk) 1.4.0 | [fastsh](https://github.com/QwinkleTee/fastsh) 2.0.3 | tersa |
|---|---|---|---|
| Systems | macOS, Linux, Windows | Windows | macOS, Linux, Windows |
| Agents | 18 | 24 | 7 |
| Which commands it shortens | 100+ with their own filter | Any that go through its tools | Any; in Codex, Gemini CLI and Cursor, tests, builds, installs and lists |
| Added to every request | about 115 tokens | about 725 tokens | 0 |
| In Claude Code, the command you approve is the one that runs | No, it runs `rtk …` | No, it uses its own tools | Yes (not with `--wrap`) |
| Small outputs (`git status`) | Also shortened | — | Left alone |
| Speed | Same as the command | Much faster on Windows | Same as the command |

[**Why tersa**](COMPARISON.md) has the tests behind this table, how to repeat them, and when another tool is a better choice.

Use one of them, not two: with rtk and tersa together, results can be cut twice. `tersa doctor` warns about it.

## Known limits

- Claude Code doesn't let a hook replace the output of a command that **failed** (non-zero exit). Those results reach Claude unchanged unless you install with `--wrap`. In our tests Claude noticed the cut and ran the command again, which costs more.
- A wrapped command prints nothing until it ends, so you don't see its progress.
- Not tested yet: Cursor with a real account, the desktop apps of Antigravity and Cursor, and a real Windows computer. If something fails there, the agent works as if tersa was not installed; please open an issue.
- Your own scripts (`python3 app.py`) are never wrapped, because tersa can't know what they do or if they end. In agents that wrap, their output stays as it is.
- **It doesn't always save.** When Claude limits its own output with `| tail`, there is little to shorten: only the tests and builds that tersa wraps still give the report of their failures. Terminal output is also a small part of the cost of a long session: see `tersa cost`.
- Lines in the middle are dropped. The important ones are kept by pattern (errors, warnings, stack frames, `file:line`, summaries); anything else can be read back with `tersa show`.
- Of long documentation only an outline stays, without the explanations. To read about one function, the agent has to ask for it (`go doc strings.Cut`): in our Go task it did so in three of five runs.
- On Windows without Git for Windows, commands run in PowerShell and `export`/variables don't persist between calls (the working directory does).

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) to build, test and add support for a new language in `outline` or a new pattern in the digest.

## License

[MIT](LICENSE)
