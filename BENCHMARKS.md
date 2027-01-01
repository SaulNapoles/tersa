# Benchmarks

[Leer en español](BENCHMARKS.es.md)

Sections 1 and 2 can be reproduced with:

```bash
go build -o tersa . && ./tersa measure bench/manifest.json
```

## 1. Output size and what survives

**Corpus:** 12 real outputs from commands run on the public Express repository and two small test scripts (npm, mocha, pytest, go, git, find, ls). They are in [`bench/corpus/`](bench/corpus).

- **Without tersa:** what Claude Code gives the model, following its [documented limits](https://code.claude.com/docs/en/tools-reference): a successful command is shown whole up to 30,000 characters, and past that only a 2,000-character preview and a file path; a failed command is cut to about 10,000 characters taken from the first 30,000, so the end of a longer output never arrives.
- **Hook:** what the Bash hook leaves. It only applies to commands that exit 0; Claude Code does not let hooks replace the output of failed commands.
- **Hook and `--wrap`:** the hook, and long tests, builds and installs wrapped before they run (`tersa install --wrap`), so the ones that fail are shortened too.
- **`run` tool:** what the optional MCP tool returns with its default budget of 6,000 characters.
- **Key facts:** strings an agent needs from each output (the failing test, the error message, file and line, the final summary, first and last items). Each cell is characters · facts still present.

| Output | Without tersa | Hook | Hook and `--wrap` | `run` tool |
|---|---:|---:|---:|---:|
| npm install (verbose log) | 2156 · 0/1 | 4107 · 1/1 | 4107 · 1/1 | 6008 · 1/1 |
| Express test suite with 1 failing test | 10040 · 0/5 | 10040 · 0/5 | 513 · 5/5 | 506 · 5/5 |
| git log --stat (120 commits) | 2155 · 1/1 | 4024 · 1/1 | 4024 · 1/1 | 6050 · 1/1 |
| find of .go files | 18862 · 2/2 | 3955 · 2/2 | 3955 · 2/2 | 5816 · 2/2 |
| go test -v (passing) | 9431 · 1/1 | 145 · 1/1 | 145 · 1/1 | 136 · 1/1 |
| go build with 2 errors | 72 · 2/2 | 72 · 2/2 | 72 · 2/2 | 80 · 2/2 |
| pytest -v with 1 failure | 10040 · 0/3 | 10040 · 0/3 | 710 · 3/3 | 703 · 3/3 |
| 3,200-line app log ending in a crash | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 2097 · 3/3 |
| npm ls --all | 19244 · 1/1 | 1520 · 1/1 | 1520 · 1/1 | 1458 · 1/1 |
| go list -json (large JSON) | 9196 · 1/1 | 1234 · 1/1 | 1234 · 1/1 | 1172 · 1/1 |
| ls -la /usr/bin | 2155 · 0/1 | 4036 · 1/1 | 4036 · 1/1 | 5954 · 1/1 |
| small git diff | 3366 · 0/0 | 3366 · 0/0 | 3366 · 0/0 | 3373 · 0/0 |
| **Total** | **96757 · 8/21** | **52579 · 10/21** | **33722 · 18/21** | **33353 · 21/21** |
| Smaller | | 46% | 65% | 66% |

The bigger difference is in what survives. When a long test run fails, Claude Code shows neither the failing test nor the summary, because they are at the end; `--wrap` and `run` keep them, in under 1,000 characters. `--wrap` doesn't touch `python3 app.py`, because tersa can't know if a program of yours ever ends. For outputs over 30,000 characters tersa sends *more* text than Claude Code's preview (4,000 to 6,000 characters instead of 2,000), in exchange for the end and the errors.

Versions before 0.3.0 of this page assumed that Claude Code always showed 30,000 characters. That is no longer true and made the savings look larger.

## 2. Session cost (a model, not a measurement)

A tool result is paid for once when it enters the context and again, at the cached rate, on every later turn. This model runs the 12 commands and then keeps working for 10 or 40 more turns.

Assumptions:

- 30,000 tokens of base context (system prompt, tools, CLAUDE.md).
- Tokens ≈ characters / 4.
- Anthropic's price ratios: cache read 0.1×, cache write 1.25×, output 5× the input price.
- 150 output tokens per tool call; 300 new tokens on each later turn.
- With the MCP tools, independent commands go in 5 batches instead of 12 calls.

Figures are in input-token equivalents (multiply by your model's input price).

| Scenario | Tool calls | Cost with 10 more turns | Cost with 40 more turns |
|---|---:|---:|---:|
| Without tersa | 12 | 160978 (0% less) | 395771 (0% less) |
| Hook | 12 | 130798 (19% less) | 332458 (16% less) |
| Hook and `--wrap` | 12 | 116643 (28% less) | 304160 (23% less) |
| Hook and MCP tools (batches) | 5 | 78284 (51% less) | 254498 (36% less) |

This is a terminal-heavy session. In a typical session much of the cost is reading and editing files, where tersa does nothing, so real savings will be lower. That is why the A/B test below matters.

## 3. Side by side with rtk

```bash
bench/compare.sh        # needs rtk installed; doesn't use Claude
```

Runs 19 real commands on copies of Express, Cobra and Zod: with a changed file, failing tests, a lint error, a crashing script and a compilation with 181 errors. rtk (1.4.0, the latest on January 1, 2027) goes through its own Claude Code hook, so it decides what to rewrite. Every column includes Claude Code's own limits. Each cell is characters · key facts present. The commands and facts were chosen by tersa's author and are in [`bench/compare.json`](bench/compare.json); facts must exist in the original output or the script stops. Measured on January 1, 2027, with tersa 0.7.1. Some outputs are longer than in earlier versions of this table because npm installs newer packages: `npm ls --all` went from 19,309 to 25,811 characters.

| Command | Without | rtk | tersa | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| `git status` | 439 · 2/2 | 113 · 2/2 | 439 · 2/2 | 439 · 2/2 | 447 · 2/2 |
| `git diff` | 690 · 2/2 | 508 · 2/2 | 690 · 2/2 | 690 · 2/2 | 696 · 2/2 |
| `git log -30` | 26803 · 1/1 | 6949 · 1/1 | 3039 · 1/1 | 3039 · 1/1 | 3033 · 1/1 |
| `git log --stat -60` | 2155 · 1/1 | 2155 · 1/1 | 4090 · 1/1 | 4090 · 1/1 | 5983 · 1/1 |
| `cat lib/response.js` | 25105 · 3/3 | 25105 · 3/3 | 25105 · 3/3 | 25105 · 3/3 | 25113 · 3/3 |
| `sed -n '300,700p' lib/response.js` | 10155 · 2/2 | 10155 · 2/2 | 10155 · 2/2 | 10155 · 2/2 | 10163 · 2/2 |
| `grep -rn 'res.send(' test` | 12216 · 3/3 | 10547 · 3/3 | 9624 · 3/3 | 9624 · 3/3 | 12224 · 3/3 |
| `grep -rn 'deprecate' lib` | 245 · 1/1 | 245 · 1/1 | 245 · 1/1 | 245 · 1/1 | 253 · 1/1 |
| `find . -name '*.js' -path './test/*'` | 2132 · 3/3 | 790 · 1/3 | 1363 · 3/3 | 1363 · 3/3 | 2148 · 3/3 |
| `find node_modules -name package.json` | 18812 · 2/2 | 1706 · 0/2 | 7826 · 2/2 | 7826 · 2/2 | 4808 · 2/2 |
| `ls -la node_modules` | 21092 · 2/2 | 929 · 1/2 | 3898 · 2/2 | 3898 · 2/2 | 3892 · 2/2 |
| `npm ls --all` | 25811 · 2/2 | 25811 · 2/2 | 1816 · 2/2 | 1816 · 2/2 | 1762 · 2/2 |
| `npm test` | 10040 · 1/3 | 10040 · 1/3 | 10040 · 1/3 | 514 · 3/3 | 516 · 3/3 |
| `npx mocha --require test/support/env --reporter spec test/ test/acceptance/` | 10040 · 1/3 | 10040 · 0/3 | 10040 · 1/3 | 514 · 3/3 | 516 · 3/3 |
| `npx eslint .` | 372 · 2/2 | 231 · 2/2 | 372 · 2/2 | 372 · 2/2 | 388 · 2/2 |
| `node bench-crash.js` | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 1110 · 3/3 |
| `go test -v ./...` | 10040 · 0/3 | 211 · 3/3 | 10040 · 0/3 | 284 · 3/3 | 285 · 3/3 |
| `go test ./...` | 7132 · 3/3 | 211 · 3/3 | 7132 · 3/3 | 337 · 3/3 | 337 · 3/3 |
| `npx tsc --noEmit -p tsconfig.json` | 10040 · 6/6 | 10040 · 6/6 | 10040 · 6/6 | 4581 · 6/6 | 4584 · 6/6 |
| **Total** | **203359 · 37/47** | **125826 · 34/47** | **125994 · 37/47** | **84932 · 44/47** | **78258 · 47/47** |

- **Where rtk is shorter:** `git status`, `git diff`, `eslint`, `find`, `ls` and, by very little, Go tests. It rewrites small outputs too. tersa leaves anything under 6,000 characters alone, except to group paths and in reports of failed tests and compiler errors.
- **Where tersa is better:** commands that rtk leaves nearly as they are, such as `npm ls`, `npm test` and `tsc`.
- **Here the hook alone is not enough.** Six of the long commands fail, and Claude Code doesn't let it change those, so its total is practically the same as rtk's. With `--wrap` it is 33% lower than rtk's.
- **What was lost:** rtk drops file names from `find` and `ls`, and doesn't help when mocha fails. `--wrap` only loses the error of `node bench-crash.js`, because it never wraps your own programs; `run` loses nothing.
- Both keep the full output of what they cut (`rtk recall`, `tersa show`).

**Smaller output is not the same as lower cost.** [JetBrains measured rtk 0.43](https://blog.jetbrains.com/ai/2026/07/rtk-claude-code-token-savings/) on 80 real tasks and found it 7.6% more expensive at low effort and no different at high effort, because sessions took more turns. That is why tersa's hook doesn't cut text that Claude asked to read (`cat`, `sed -n`, `git diff`). The real cost of both is in sections 4 to 6.

## 4. Real A/B test in Claude Code

[`bench/ab.sh`](bench/ab.sh) gives Claude Code the same tasks N times without tersa and N times with tersa, in Express. It compares the `total_cost_usd` and number of turns that Claude Code itself reports. Each run uses your Claude plan or API credit. There are two scenarios, reported separately:

- **`long`: commands that work and print a lot.** `npm test` with the whole suite passing, `npm ls --all` and `git log --stat -30`, without pipes. Claude reports how many tests pass, how many packages there are and which 3 commits touched the most files.
- **`broken`: a failing test.** Claude fixes it, then reports the dependency count and the last commits.

**The hook doesn't shorten commands that end with an error.** Claude Code sends them to another event (`PostToolUseFailure`), which can't replace the output. So in `broken` the hook can't touch an `npm test` that fails; it can only act on the commands that exit 0. To shorten the ones that fail there is `tersa install --wrap`, which this script doesn't use: its cost is measured in section 6.

At the end, the script shows how many outputs tersa cut, with `tersa stats --project express`. If a scenario has 0, its cost difference says nothing about tersa.

```bash
bench/ab.sh 3            # 3 runs per side and scenario, model sonnet
ONLY=long bench/ab.sh 3  # a single scenario (long or broken)
MODEL=opus bench/ab.sh 5
RTK=1 bench/ab.sh 3      # adds a third side with rtk's hook
MCP=1 bench/ab.sh 3      # tersa with its MCP tools, not only the hook
```

### Result of `long`: 83% less in 15 runs, after fixes that came from this same task

December 29, 2026, Claude Code 2.1.358, sonnet model, the final tersa 0.7.0 with only the hook, 15 runs per side, one at a time. Cost in USD · turns.

| Round | Without | With the tersa hook |
|---|---:|---:|
| 1 | 0.165 · 9 | 0.058 · 4 |
| 2 | 0.128 · 9 | 0.026 · 4 |
| 3 | 0.190 · 7 | 0.025 · 4 |
| 4 | 0.129 · 10 | 0.024 · 4 |
| 5 | 0.191 · 7 | 0.025 · 4 |
| 6 | 0.137 · 10 | 0.024 · 4 |
| 7 | 0.191 · 7 | 0.025 · 4 |
| 8 | 0.187 · 7 | 0.025 · 4 |
| 9 | 0.109 · 7 | 0.026 · 4 |
| 10 | 0.145 · 9 | 0.025 · 4 |
| 11 | 0.137 · 10 | 0.025 · 4 |
| 12 | 0.201 · 8 | 0.026 · 4 |
| 13 | 0.136 · 8 | 0.026 · 4 |
| 14 | 0.108 · 8 | 0.024 · 4 |
| 15 | 0.204 · 8 | 0.025 · 4 |
| **Average** | **0.157 · 8.3** | **0.027 · 4.0** |
| **Median** | **0.145** | **0.025** |
| **Right answers** | **15/15** | **15/15** |

**Don't take 83% as what tersa saves.** It is one task in one project, and tersa was changed three times because of what this task showed. Section 5 has other tasks. What changed is that Claude no longer looks twice: in the 15 runs with tersa it ran the three commands and answered.

**What 15 runs tell, and what they don't.**

- The difference is not luck: the most expensive run with tersa ($0.058) cost about half of the cheapest one without it ($0.108). Resampling these runs puts the savings between 79% and 85%, in 95 of 100 cases. That range is only for this task.
- We compared each of the 30 answers with the output of the commands. But 15 right answers in a row don't prove that it never fails: an error in up to about one of every five sessions could still go unseen in 15 runs.
- An earlier build of 0.7.0, with the same count of packages, got 5 of 5 right and cost 80% less the same day (0.156 · 8.8 without, 0.031 · 4.0 with). After it we fixed how tersa shortens tests, `git log` and outputs of several programs, and measured again.

**Before the last fix, 4 of 15 answers were wrong with tersa, and none without it.** These are three earlier measurements of 0.7.0 on the same day, five runs per side each:

| Measurement | Without | With the tersa hook | Difference | Right with tersa |
|---|---:|---:|---:|---:|
| First | 0.143 · 9.4 | 0.058 · 6.6 | 59% less | 4/5 |
| Second | 0.137 · 9.0 | 0.061 · 6.0 | 55% less | 4/5 |
| Third | 0.138 · 9.2 | 0.044 · 6.0 | 68% less | 3/5 |

- **The mistake was always the number of packages.** Claude had the whole list (`tersa show ID --all | awk …`), but its `awk` skipped the lines drawn with `├─┬`. Without tersa it counted with `npm ls --all --parseable` or with npm's lock file, which are easier to count.
- **The fix:** tersa now counts the packages of `npm ls` itself and writes the totals under the tree. We compared them with npm's own count in Express and in four projects that are not part of this test: axios, npm, Commander and yargs. When a line of the tree is in doubt, as in Mocha, it gives no totals.
- **The other fix:** the newest commit of `git log` was cut without saying so, and lost its number of files. Claude had to ask for it.
- **Claude also read less.** Without tersa it opened the messages of the three commits and its summaries have more detail. With tersa it mostly summarized them from their subjects, and said so. Part of the savings comes from there.
- "How many packages" has more than one right answer: 424 installed, 393 distinct (name and version) or 681 entries in the tree. We accepted any of them. The number of tests and the three commits were right in every run.

**With 0.6.0, the same day,** the averages were 0.144 · 9.2 without and 0.119 · 8.8 with tersa: 17% less, or 7% without the round that it got wrong, and two of the five rounds cost more. That wrong answer was tersa's fault: `tersa show ID | awk …` stopped at 12,000 characters without a visible warning, and Claude counted 201 packages. In other rounds it noticed the cut and asked again by parts, which cost turns. That is why 0.7.0 has `--all` and warns on stderr. In the first measurement of 0.7.0, Claude used `--all` to count in all five rounds.

### Result of `broken`: no savings on this task

December 23, 2026, Claude Code 2.1.352, model sonnet, tersa 0.3.0 (hook and MCP tools), rtk 1.1.0. Cost in USD · turns. All nine runs fixed the test.

| Round | Without | With tersa | With rtk's hook |
|---|---:|---:|---:|
| 1 (cold cache) | 0.144 · 5 | 0.146 · 4 | 0.139 · 4 |
| 2 | 0.042 · 3 | 0.051 · 4 | 0.048 · 4 |
| 3 | 0.042 · 3 | 0.081 · 7 (disturbed) | 0.048 · 4 |

- **There was nothing to compact.** Claude limited the output itself (`npm test 2>&1 \| tail -40`) and joined commands with `;` in one Bash call. No result went over 2,300 characters, so neither tersa's hook nor `run` had anything to cut, and `run_batch` saved no turns.
- **The MCP tools have a fixed price:** 1,034 more tokens in every request. The hook alone adds none.
- In round 3 with tersa a second, unrelated test failed once and Claude looked into it. The sides were running at the same time and probably disturbed each other; the script now runs them one by one. An earlier single round, one side at a time, cost 0.047 without, 0.098 with tersa and 0.058 with rtk.
- Three rounds of one task can't measure small differences. They do show that the savings of sections 1 to 3 only appear when a long output actually reaches Claude.

### The same task with only the hook

Same day, tersa 0.4.0 as it is installed by default, one run at a time. Cost in USD · turns. All six runs fixed the test.

| Round | Without | With tersa's hook |
|---|---:|---:|
| 1 | 0.057 · 4 | 0.054 · 4 |
| 2 | 0.041 · 3 | 0.040 · 3 |
| 3 | 0.040 · 3 | 0.058 · 4 (cold cache) |
| **Average** | **0.046** | **0.051** |

The hook never acted: the largest result had 1,883 characters. In rounds 1 and 2 the first request was the same size on both sides, so the fixed price of the MCP tools is gone. Round 3 took one more turn and found less of its prompt in the cache, which is normal variation between runs. On a task like this, expect no savings.

The same prompt can take different paths, so 3 to 5 runs per side give a direction, not an exact figure. Results from your machine are welcome in an issue or pull request.

## 5. Real cost when long outputs reach Claude

[`bench/ab-long.sh`](bench/ab-long.sh) asks Claude Code to run five commands exactly as written and answer five questions. Each tool is installed as its own installer does it, in its own copy of the project: tersa's hook, and rtk's hook with its `RTK.md`. January 1, 2027, Claude Code 2.1.358, model haiku, tersa 0.7.1, rtk 1.4.0, five runs per side. Average cost in USD · turns. All 60 answers were right.

| Task | Without | rtk | tersa | tersa vs. nothing | tersa vs. rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0112 · 6.0 | 0.0071 · 7.4 | **0.0041 · 6.0** | 63% less | 42% less |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0092 · 7.0 | 0.0061 · 7.0 | **0.0050 · 7.4** | 46% less | 18% less |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0090 · 6.0 | 0.0084 · 8.0 | **0.0054 · 6.0** | 40% less | 36% less |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0105 · 6.0 | 0.0070 · 7.8 | **0.0043 · 6.0** | 59% less | 39% less |

- **What costs is looking again.** With rtk, Claude ran one to three more commands in every run to find something that rtk had left out: a file name, an exact size, whether a folder exists. With tersa it happened only in Go. There Claude had to search for the file of a test, as it also did with nothing, and in three of five runs it read again what `strings.Cut` returns: the outline that tersa makes of `go doc` doesn't say it. In the other two it answered that from memory, and said so.
- **Which task is fair.** Commander's commands and questions were written before seeing what any tool did with them, and it was measured before changing anything for it: 0.0101 without, 0.0068 with rtk and 0.0050 with tersa (50% and 26% less). Then we fixed what Claude had looked up again, and the table shows the current version. The other three projects had already been used to improve tersa.
- **Compare within a row.** The same task costs up to 20% more or less from one batch to another, because of what is already in the prompt cache.
- **These tasks force long outputs.** They show what the hook is worth when they happen, not how often they happen: see section 4.
- **Earlier versions.** With tersa 0.6.0, on December 23, 2026, the savings against nothing were 63% in Express, 48% in Go, 40% in Flask and 55% in Commander. With 0.5.0, the same day: 51%, 39% and 34% in the first three. The Go task runs on the source of tersa itself, which has grown since then.

## 6. Real cost when a long command fails

[`bench/ab-fail.sh`](bench/ab-fail.sh) asks Claude Code to run one command that fails. In Express and Cobra, a test suite with one broken test: which one, in which file and line, and what it expected. In Zod, a compilation with 181 errors after a field was renamed in one place only: which files it broke, and which errors have another cause. Same date, versions and model as section 5, 5 runs per side. Average cost in USD · turns · right answers.

| Task | Without | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0028 · 4.4 · 5/5 | 0.0024 · 3.2 · 2/5 | 0.0024 · 3.2 · 1/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0026 · 3.8 · 5/5 | **0.0010 · 2.0 · 5/5** | 0.0026 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0041 · 4.8 · 5/5 | 0.0047 · 5.6 · 5/5 | 0.0045 · 4.6 · 5/5 | **0.0034 · 3.6 · 5/5** |

- **With `--wrap`, the command ran only once in all 15 runs.** Without tools Claude ran it 32 times, whole or in part, and 25 with rtk, because the first time it didn't see what it needed.
- **Without help, it sometimes doesn't find the failure.** Claude Code cuts a failed command to 10,000 characters, and what comes after the first 30,000 never arrives. In Express the error was there. rtk leaves `npm test` as it is, and the hook can't act, so in the first three columns Claude read exactly the same text: 8 of those 15 answers were right, and how they are spread is chance. In the other 7 it gave up, named another test, or swapped the expected value and the real one. Giving up is cheaper, which lowers those averages.
- **A hook that acts after the command can't fix that:** Claude Code doesn't let it replace the output of a command that failed, and that is why `--wrap` exists. The hook acted in only one of these 15 runs, in Zod, because Claude ended its line with `; echo "EXIT:$?"`. Any other difference between "Without" and "tersa" is chance.
- **With Go, rtk and tersa are equal:** both leave the failure in under 300 characters.
- **In Zod every answer named the right files and the two errors with another cause.** Some gave a wrong count of errors, which the question didn't ask for. Part of the cost is the code that Claude read afterwards to explain them.

## 7. Other agents

[`bench/agents.sh`](bench/agents.sh) installs each tool in the real Claude Code 2.1.357, Codex 0.180.0, Gemini CLI 0.74.1, OpenCode 1.19.6, Antigravity CLI 1.6.3 and Copilot CLI 1.0.129, in temporary folders, and runs one command. A fake model on the same computer asks for the command and records what it gets back, so it needs no account and costs nothing. It measures size and facts, not cost. December 23, 2026, tersa 0.6.0, rtk 1.4.0. We have not repeated this test with 0.7.1; since 0.7.0 the note under each shortened output has 32 to 37 characters more. Characters received · key facts.

**Commands that fail.** `go test` in Cobra and `npm test` in Express with one broken test; `tsc` in Zod with 181 errors, two of them with another cause. They are the projects that `bench/ab-fail.sh` prepares. Codex ran `npm test` without its sandbox, because Express's tests open network ports.

| Agent | | `go test -v` | `go test` | `npm test` | `tsc` |
|---|---|---:|---:|---:|---:|
| Claude Code | without | 10,040 · 0/3 | 7,141 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | rtk | 222 · 3/3 | 222 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | tersa | 10,040 · 0/3 | 7,141 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | tersa `--wrap` | 264 · 3/3 | 317 · 3/3 | 493 · 3/3 | 4,538 · 4/4 |
| Codex | without | 10,211 · 0/3 | 7,235 · 3/3 | 9,859 · 3/3 | 10,208 · 4/4 |
|  | rtk | 314 · 3/3 | 314 · 3/3 | 9,859 · 3/3 | 10,209 · 4/4 |
|  | tersa | 356 · 3/3 | 409 · 3/3 | 586 · 3/3 | 4,632 · 4/4 |
| Gemini CLI | without | 41,286 · 0/3 | 7,559 · 3/3 | 41,748 · 3/3 | 21,990 · 4/4 |
|  | rtk | 397 · 3/3 | 397 · 3/3 | 41,746 · 3/3 | 22,157 · 4/4 |
|  | tersa | 440 · 3/3 | 493 · 3/3 | 682 · 3/3 | 4,750 · 4/4 |
| OpenCode | without | 51,470 · 3/3 | 7,130 · 3/3 | 49,677 · 3/3 | 21,700 · 4/4 |
|  | rtk | 211 · 3/3 | 211 · 3/3 | 49,663 · 3/3 | 21,790 · 4/4 |
|  | tersa | 266 · 3/3 | 319 · 3/3 | 496 · 3/3 | 4,540 · 4/4 |
| Antigravity | without | 10,657 · 0/3 | 8,111 · 3/3 | 10,625 · 3/3 | 10,900 · 4/4 |
|  | rtk | 387 · 3/3 | 387 · 3/3 | 10,568 · 3/3 | 10,990 · 4/4 |
|  | tersa | 428 · 3/3 | 481 · 3/3 | 1,314 · 3/3 | 5,383 · 4/4 |
| Copilot CLI | without | 1,046 · 0/3 | 7,169 · 3/3 | 1,046 · 0/3 | 1,046 · 2/4 |
|  | rtk | 250 · 3/3 | 250 · 3/3 | 1,042 · 0/3 | 1,042 · 2/4 |
|  | tersa | 292 · 3/3 | 345 · 3/3 | 521 · 3/3 | 4,566 · 4/4 |

**Commands that work,** in Express:

| Agent | | `git log -30` | `ls -la node_modules` |
|---|---|---:|---:|
| Claude Code | without | 26,298 · 1/1 | 20,864 · 2/2 |
|  | rtk | 6,654 · 1/1 | 917 · 1/2 |
|  | tersa | 2,942 · 1/1 | 3,807 · 2/2 |
|  | tersa `--wrap` | 2,942 · 1/1 | 3,807 · 2/2 |
| Codex | without | 10,208 · 1/1 | 10,208 · 1/2 |
|  | rtk | 6,760 · 1/1 | 1,022 · 1/2 |
|  | tersa | 3,047 · 1/1 | 3,912 · 2/2 |
| Gemini CLI | without | 26,991 · 1/1 | 21,264 · 2/2 |
|  | rtk | 6,925 · 1/1 | 1,136 · 1/2 |
|  | tersa | 3,148 · 1/1 | 3,996 · 2/2 |
| OpenCode | without | 26,299 · 1/1 | 20,865 · 2/2 |
|  | rtk | 6,655 · 1/1 | 918 · 1/2 |
|  | tersa | 2,942 · 1/1 | 3,807 · 2/2 |
| Antigravity | without | 10,653 · 1/1 | 10,545 · 1/2 |
|  | rtk | 7,105 · 1/1 | 1,232 · 1/2 |
|  | tersa | 3,100 · 1/1 | 3,890 · 2/2 |
| Copilot CLI | without | 1,046 · 1/1 | 1,046 · 0/2 |
|  | rtk | 6,694 · 1/1 | 957 · 1/2 |
|  | tersa | 2,982 · 1/1 | 3,847 · 2/2 |

- **The facts** are the name of the broken test, its file and line, and the assertion; in Zod, the error with another cause and three files; in `ls`, two packages.
- **With Go, rtk is a little shorter than tersa,** with the same facts. It leaves `npm test` and `tsc` nearly as they are.
- **Claude Code needs `--wrap`** for commands that fail: it doesn't let a hook change their output afterwards.
- **OpenCode doesn't tell the model that a command failed.** tersa's result is the only one that shows the exit code.
- **What an agent shows on its own** depends on where the facts are. Codex keeps 10,000 characters of the start and the end. Claude Code does the same with a command that fails, but only from its first 30,000. Copilot CLI gives about 1,000 of the start and the name of a file with the rest.

**Commands that take long.** Antigravity sends to the background what takes over 10 seconds, and Copilot CLI over 30 unless the model asks to wait longer. They give the output later in another way. A `make` that prints the failed `go test -v` after 14 and 34 seconds:

| Agent | Takes | Without | rtk | tersa |
|---|---:|---:|---:|---:|
| Antigravity | 14 s | 11,252 · 0/3 | 3,159 · 0/3 | **1,445 · 3/3** |
| Copilot CLI | 34 s | 1,334 · 0/3 | 2,295 · 0/3 | **624 · 3/3** |

Here rtk only sees `make`. If the agent runs `go test` itself, rtk keeps the failure too.

**Permission rules.** In the real Antigravity CLI: with a rule that allows `make`, tersa doesn't wrap it and shortens its result afterwards; with rules for `make` and `tersa-wrap` it wraps it; a rule that denies it still denies it; without rules, Antigravity asks or not as it does without tersa.

**Cursor** needs an account even to start, so we could not run it. We read in the code of its CLI how it uses the hook's answer, and checked that tersa's has that form.

**Shells.** `TestRandomLinesDoTheSame` writes random command lines (quotes, variables, globs, `&&`, subshells) and compares what each one prints and its exit code, with and without `tersa-wrap`, in zsh, bash, sh, dash, ksh and tcsh. In a real terminal, Ctrl-C stops a wrapped command and leaves nothing running. fish and nushell were not tested, and on Windows only what our CI and Wine cover.

## 8. fastsh on the recorded outputs

[fastsh](https://github.com/QwinkleTee/fastsh) (2.0.3) runs on Windows only. To compare it, [`bench/fastsh.py`](bench/fastsh.py) makes its `run` tool execute a small program that prints each recorded output of section 1 and exits with the same code. We ran it under Wine 11.23 on January 1, 2027; the tersa columns are from 0.7.1. Characters · key facts:

| Output | fastsh, as installed | fastsh, compact, 8,000 bytes | fastsh, compact, 4,000 bytes | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| npm install (verbose log) | 16002 · 1/1 | 7676 · 1/1 | 3664 · 1/1 | 4107 · 1/1 | 6008 · 1/1 |
| Express test suite with 1 failing test | 14679 · 2/5 | 7286 · 2/5 | 3605 · 2/5 | 513 · 5/5 | 506 · 5/5 |
| git log --stat (120 commits) | 32657 · 1/1 | 7894 · 1/1 | 3892 · 1/1 | 4024 · 1/1 | 6050 · 1/1 |
| find of .go files | 16346 · 2/2 | 7873 · 2/2 | 3887 · 2/2 | 3955 · 2/2 | 5816 · 2/2 |
| go test -v (passing) | 9448 · 1/1 | 768 · 1/1 | 768 · 1/1 | 145 · 1/1 | 136 · 1/1 |
| go build with 2 errors | 98 · 2/2 | 98 · 2/2 | 98 · 2/2 | 72 · 2/2 | 80 · 2/2 |
| pytest -v with 1 failure | 751 · 3/3 | 751 · 3/3 | 751 · 3/3 | 710 · 3/3 | 703 · 3/3 |
| 3,200-line app log ending in a crash | 16177 · 2/3 | 7805 · 2/3 | 3778 · 2/3 | 10040 · 0/3 | 2097 · 3/3 |
| npm ls --all | 12933 · 1/1 | 6079 · 1/1 | 3925 · 1/1 | 1520 · 1/1 | 1458 · 1/1 |
| go list -json (large JSON) | 9213 · 1/1 | 1137 · 1/1 | 1137 · 1/1 | 1234 · 1/1 | 1172 · 1/1 |
| ls -la /usr/bin | 16159 · 1/1 | 7814 · 1/1 | 3812 · 1/1 | 4036 · 1/1 | 5954 · 1/1 |
| small git diff | 3383 · 0/0 | 3383 · 0/0 | 3383 · 0/0 | 3366 · 0/0 | 3373 · 0/0 |
| **Total** | **147846 · 17/21** | **58564 · 17/21** | **32700 · 17/21** | **33722 · 18/21** | **33353 · 21/21** |

- **As installed, it cuts at 16,384 characters** and keeps the start and the end. With `compact` it also folds lines, and the limit can be lowered.
- **It is as good as tersa with pytest and Go.** In Express it keeps the assertion but loses the name of the test and the totals, and in the long log it loses a warning in the middle. There it does better than `--wrap`, which never touches your own programs.
- **Its tools are part of every request:** 5,551 characters of definitions, about 725 tokens by its author's count.
- **Its main advantage is not measured here: speed on Windows.** Its [own measurements](https://github.com/QwinkleTee/fastsh/blob/main/BENCHMARKS.md) report 31% less time on batch-heavy jobs at a 5% higher price, and an 18% higher price on six everyday tasks.
