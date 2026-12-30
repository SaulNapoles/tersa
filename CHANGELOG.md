# Changelog

[Leer en español](CHANGELOG.es.md)

tersa follows [Semantic Versioning](https://semver.org) (SemVer). [When each number goes up](CONTRIBUTING.md#version-numbers).

## 0.7.1

- The first version that can be downloaded. It does the same as 0.7.0, which was published for a few hours on December 30, 2026, and withdrawn when the repository was created again.
- The templates for issues and pull requests speak of any agent, and the page to open an issue has a link to report security problems in private.

## 0.7.0

- **`tersa show` says when something is missing.** It stops at 12,000 characters, and in a pipe nobody saw it: Claude counted packages with `tersa show ID | awk …` and gave a wrong number. Now a warning on stderr says how many characters are missing and how to ask for everything.
- **`tersa show ID --all`** prints the whole output, without limit, header or line numbers, to count or filter it. The note that the hook leaves suggests it, and is 32 to 37 characters longer for that.
- tersa now says that it follows Semantic Versioning, and `CONTRIBUTING.md` explains when each number goes up. A test checks that `tersa version` is the last one in this file.
- `bench/ab.sh` has a second scenario, with long commands that end without an error, which is what the hook can shorten. It reports each scenario separately and how many outputs tersa cut, and a run that fails no longer stops the script. `BENCHMARKS.md` explains that the hook doesn't shorten commands that end with an error.
- **Fixed: `irm … | iex` failed on Windows** before it downloaded anything ("Cannot bind argument to parameter 'Path'"), and later on in a Windows PowerShell started from PowerShell 7.
- **The installers don't install what they can't verify.** If `SHA256SUMS` had no line for the binary, they installed it without checking. Also, `curl … | sh` used a `dist/tersa-…` of the current folder if there was one; now only an `install.sh` run from a copy of the repository does that.
- **Fixed: with a full disk, tersa cut an output and pointed to a copy that wasn't whole.** Now, without a whole copy, the hook leaves the output as it was.
- **Old outputs are really deleted.** In the hook, tersa could end before deleting what was older than 48 hours. The variables that the MCP server leaves behind when it is killed are deleted too.
- **Settings files are replaced in one step,** so a computer that stops halfway doesn't leave half a file. Links and permissions stay as they were. A settings file with something after its closing brace is no longer accepted: that part was lost.
- **`npm ls` comes with its packages counted**: different ones, installed copies and entries of the whole tree. Counting them from the drawing went wrong in 4 of 15 measured sessions; now 15 of 15 were right in the same task. [How it was measured](BENCHMARKS.md).
- A long `git log` says when the newest commit is cut and how many files it touched. Before, everything after its line 15 was missing without a word.
- **When two programs share one output, the summary no longer hides one of them.** `mypy . ; go test ./...`, a `make check` or an npm script with a linter before the tests could lose the errors of the linter under a text that said "complete report" or "all that the failed ones reported". Now they stay, or tersa says how many lines look like errors, or it cuts the output with marks. A test tries every pair of 14 kinds of output.
- **tersa never says "The tests passed" when it knows that the command failed.** Jest does that when the coverage is below its threshold. Claude Code's hook doesn't get the exit code, so there tersa keeps the line about the threshold.
- **Failed tests are grouped only when their whole error is the same,** with what was expected and what came. Before, every `toBe` of Jest was one error. If they don't fit, tests whose errors differ only in numbers go together, and it says so. Jest's `FAIL file` lines are no longer counted as failures: 30 were reported as 60.
- `git log` followed by another command, or with `--name-only`, no longer loses what isn't a commit.
- The line numbers of the omitted lines in stderr are the ones of the saved output, for `tersa show ID -l`.
- On Windows, the note under a wrapped command names `tersa`, not `tersa-wrap`, which can't show anything.
- `install.ps1` leaves the variables of your PATH, such as `%USERPROFILE%`, as you wrote them.
- **`tersa uninstall` deletes the saved outputs,** which can contain secrets, once no agent uses tersa. Before, they stayed forever. Your savings (`usage.log`) stay, and it says where.
- Release files have a GitHub attestation, which proves which workflow and commit built them. [How to check it](SECURITY.md).
- `tersa uninstall` no longer takes the hook of another tool for its own because a folder of its path is called `tersa`.
- In Copilot CLI, a result that is marked as a failure keeps its mark when tersa shortens it.
- A mistake of tersa in one MCP request no longer stops the server.
- Release binaries are built with the current Go, after the tests pass on Linux, macOS and Windows, and only if the tag is the version of the program.

## 0.6.0

- **Cheaper than 0.5.0 in the same tasks.** Sessions with long outputs in Claude Code cost 40% to 63% less than without tersa (34% to 51% with 0.5.0), and 13% to 43% less than with rtk 1.4.0. [How it was measured](COMPARISON.md).
- **Tested in six real agents.** Antigravity CLI and Copilot CLI join Claude Code, Codex, Gemini CLI and OpenCode, and both needed fixes: they hand a long output over as a file, and tersa now reads it whole. Cursor was only checked against its code.
- **Commands that take long.** Antigravity sends to the background what takes more than ten seconds, and its output arrives in a message that no hook can change. Tests and builds are now wrapped there before they run: 11,300 characters without the failure become 1,400 with it. In Copilot CLI, tersa also shortens what the agent reads later from such a command.
- **A wrapped command keeps your line.** `cd web && npm test` now becomes `cd web && tersa-wrap npm test`: your agent's own shell still reads quotes, variables, globs, `&&` and exit codes. Before, a program that was a function or an alias of your shell, such as `rg` in Claude Code, ended in "command not found". Those are now left alone.
- **`tersa-wrap`**, a second name that `tersa install` creates next to tersa. It can only run the tests, builds, installs and listings on tersa's list, so you can allow it without allowing `tersa run`.
- **Compiler and linter errors** (tsc, ESLint, mypy, ruff, clang, gcc, Go, MSBuild): each message once, with every place where it happens. 48,000 characters of `tsc` become 4,400, with all 386 positions.
- **Long lists of files** (`find`, `git ls-files`, `rg --files`, `ls -la`) keep every name, by folder. When they don't fit, the small folders are listed and the big ones only say how many files they have: 330,000 characters of `find . -type f` in Express become 3,600, with the whole project except its `node_modules`. Before, the middle was cut. It also works with `ls -R` and with `ls -la` of several folders.
- **Searches that find a lot** (`grep`, `rg`, `git grep`) keep every match with its file and line, and less text of each one: 25,700 characters with 391 matches become 12,900 with all of them. Before, 124 were missing and Claude searched again. If not even that fits, tersa says how many each file has. What a search finds in saved logs is no longer taken for a report of failed tests.
- **Long documentation** (`man`, `go doc`, `pydoc`, `--help`) becomes an outline with its headings, functions and options, instead of a text with gaps: `pydoc argparse` goes from 29,900 characters to 7,500, with every class, function and argument.
- **Tests and builds that end in `| tail -40`** or `| head -50`, as agents often write them: where tersa wraps commands, the agent gets the report of the failures even if they were outside those lines. Without a report, the output stays as it was.
- **Many failed tests at once** are grouped by error, so hundreds of tests that fail for one reason don't hide the one that fails for another.
- Reports of failed tests also for `cargo test`, for `go test` without `-v`, and for outputs from 1,500 characters.
- **Only agents that are really there.** `tersa install` no longer takes an empty folder for an installed agent.
- **Your rules in other agents are respected:** a program that a rule of Codex, Gemini CLI, Cursor or Antigravity mentions is not wrapped.
- Commands that never end (`npm run test:watch`) or that change something outside your project (deploy, publish, migrate) are not wrapped.
- `tersa doctor` says when each agent last called tersa, so you can tell a hook that works from one that is ignored.
- `tersa stats` compares with what the agent itself would have shown, which is already cut when an output is very long. New figures are smaller and closer to the truth. It also counts what was saved inside a sandbox, such as Codex's, which was missing.
- Long outputs take a quarter of the time: 0.2 seconds for 600,000 characters.
- With Gemini CLI, a wrapped command that takes long no longer looks stuck.
- In a sandbox where nothing can be saved, complete reports are still shortened.
- `tersa uninstall` also reaches agents that are gone or were set up by name, and leaves no empty files behind. On Windows, where `tersa-wrap.exe` can't be deleted while tersa runs, it says so.
- Fixed on Windows: a wrapped command was printed whole instead of shortened.
- If tersa itself fails, your agent gets the output as it was.
- Fixed: `tersa run -- grep "a b" file` lost the quotes.

## 0.5.0

- **Works with other agents**, not only Claude Code: Codex, Antigravity, Cursor, Gemini CLI, Copilot CLI and OpenCode. `tersa install` sets up the ones it finds; `--agent codex,cursor` chooses. Codex, Gemini CLI and OpenCode were tested with the real programs (`bench/agents.sh`); Antigravity, Cursor and Copilot CLI follow their documentation and have not been run yet.
- **Failed tests and builds in Claude Code**, with `tersa install --wrap` (optional). Claude Code can't replace the output of a command that fails, so tersa wraps known test, build and install commands before they run. It only acts in the modes that don't ask for each command, and never on a program that one of your permission rules mentions.
- **Reports of failed tests** are recognized (Go, Mocha, Jest, Vitest, `node --test`, pytest, unittest, RSpec, PHPUnit): only the failures and the totals are kept. A 71,000-character Mocha run becomes 478 characters, a 51,000-character `go test -v` 250.
- **Runs where every test passed** become the totals, the skipped tests and the warnings: 11,600 characters of `go test -v` become 170.
- **A long `git log`** keeps every commit that fits, one per line, after the newest one in full. Before, the middle was cut.
- Matches of a search are grouped by file whenever that is enough to fit, so nothing is omitted.
- `tersa cost` shows what fills the start of your sessions: connectors, skills, agents and CLAUDE.md files.
- The hook leaves alone outputs under 6,000 characters (it was 4,000) and cuts that save less than 1,500, and cuts searches less (up to 16,000 characters): a second look costs more.
- The hook understands more commands that read text: `sed -n … | cut …`, loops with `cat`, `gh pr diff`, scripts written inline, `--help`.
- Saved outputs go to the temporary folder when the cache can't be written, as in Codex's sandbox.
- New benchmarks: failing tests (`bench/ab-fail.sh`), other agents (`bench/agents.sh`) and fastsh (`bench/fastsh.py`). The comparison with rtk uses its version 1.4.0. New page: [why tersa](COMPARISON.md).

## 0.4.0

- **`tersa install` only adds the hook.** The MCP tools add about 1,000 tokens to every request and didn't lower the cost in our tests, so they are now optional (`--mcp`). If you already have them, `tersa install --no-mcp` removes them.
- New `tersa cost`: where the cost of your sessions goes, from your local transcripts, and an estimate of what compacting earlier would save.
- New `tersa tune`: sets Claude Code's `autoCompactWindow` (`--undo`, `--dry-run`).
- Trees (`npm ls`, `cargo tree`, `tree`) keep their first levels and count what is below, instead of losing the middle.
- Outputs too short to be cut still lose colors, progress bars and repeated paths, when that removes at least 15%.
- Shorter gap markers and footer, with a `tersa show` command that works without the MCP server.
- `tersa run` chooses its budget from the command, like the MCP tool.
- Fixed: `tersa install` could drop fields it didn't know from other tools' hooks.
- New real cost test with long outputs (`bench/ab-long.sh`): 55% and 29% less than Claude Code alone. `bench/ab.sh` now tests the hook alone (`MCP=1` for the tools, `RTK=1` for rtk).

## 0.3.0

- The hook no longer cuts text that Claude asked to read (`cat`, `sed -n`, `head`, `git diff`, `git show`…). Logs are still compacted.
- Fixed: for outputs over 30,000 characters the hook only saw the first part, so errors after it and the end were lost, and the "full output" copy was incomplete. It now reads the whole output that Claude Code saves.
- Search results are grouped by file and paths by folder, without losing any. Searches get a larger budget.
- Runs of passing tests are folded to the first, a count and the last.
- `run` and `run_batch` choose their budget from the command.
- The MCP tool texts are about a quarter shorter; they are sent with every request.
- `tersa doctor` warns when rtk or fastsh also has a hook on Bash.
- Benchmarks redone with Claude Code's current limits. The previous figures overstated the savings. New side-by-side comparison with rtk (`bench/compare.sh`).

## 0.2.1

- `tersa stats` shows the total and the savings per project (git repository or folder), most saved first.
- `tersa stats --project NAME` shows a single project.

## 0.2.0

First public release.

- Bash `PostToolUse` hook that compacts large outputs and saves the full copy.
- MCP server with `run`, `run_batch`, `show` and `outline`.
- macOS (Intel and Apple silicon), Linux and Windows (Git Bash, PowerShell fallback).
- One-line installers with checksum verification, `tersa install`, `tersa uninstall`, `tersa doctor`, `tersa stats`.
- Benchmark corpus and A/B harness for Claude Code.
