#!/bin/bash
# Real test in Claude Code when long outputs do reach Claude: it runs five
# commands and answers five questions, without any tool, with tersa's hook and,
# if it is installed, with rtk. Four projects: Express, tersa itself, Flask and
# Commander. ONLY=flask runs a single one (express, tersa-src, flask, commander).
# Each run uses your Claude plan or API credit (about $0.01 with haiku).
# Usage: bench/ab-long.sh [rounds]   (default 5)
# Needs: claude, git, node, npm, go, python3 and tersa. Written for macOS: /usr/sbin/cron
# is somewhere else on Linux.
set -euo pipefail
N="${1:-5}"
MODEL="${MODEL:-haiku}"
TERSA="${TERSA:-$(command -v tersa)}"
here="$(cd "$(dirname "$0")/.." && pwd)"
work="${WORK:-$(mktemp -d /tmp/tersa-long.XXXXXX)}"
export TERSA_HOME="$work/tersa-home" # keeps this out of your `tersa stats`
echo "Work directory: $work"
projects="${ONLY:-express tersa-src flask commander}"
mkdir -p "$work/cfg"
clone() { # name, address, version
  [ -d "$work/$1" ] || git clone -q "$2" "$work/$1"
  git -C "$work/$1" -c advice.detachedHead=false checkout -q "$3"
}
for project in $projects; do
  case $project in
    express)
      clone express https://github.com/expressjs/express.git 43fca52d
      (cd "$work/express" && npm install --no-audit --no-fund --silent) ;;
    tersa-src)
      mkdir -p "$work/tersa-src/bench"
      # some tests read the installers and the changelogs
      cp "$here"/*.go "$here/go.mod" "$here"/install.* "$here"/CHANGELOG*.md "$work/tersa-src/"
      cp -R "$here/bench/corpus" "$work/tersa-src/bench/"
      (cd "$work/tersa-src" && go test ./... > /dev/null) ;;
    flask) clone flask https://github.com/pallets/flask.git 3.0.3 ;;
    commander)
      clone commander https://github.com/tj/commander.js.git v12.1.0
      (cd "$work/commander" && npm install --no-audit --no-fund --silent) ;;
  esac
done
cd "$work/cfg"
echo '{"mcpServers":{}}' > none.json
echo '{}' > without.json
printf '{"hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"%s hook"}]}]}}' "$TERSA" > tersa.json
echo '{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"rtk hook claude"}]}]}}' > rtk.json
sides="without tersa"
command -v rtk > /dev/null && sides="$sides rtk"
# Every side works in its own copy of the project, set up the way each tool
# installs itself: rtk also adds a text for the agent (RTK.md).
rtk_text() { # prints it, from a temporary install
  local h="$work/rtkhome"
  mkdir -p "$h/.claude"
  HOME="$h" CLAUDE_CONFIG_DIR="$h/.claude" rtk init -g --auto-patch < /dev/null > /dev/null 2>&1 || true
  cat "$h/.claude/RTK.md"
}
copies() { # project
  local side
  for side in $sides; do
    [ -d "$work/$1-$side" ] || cp -R "$work/$1" "$work/$1-$side"
  done
  if [ -d "$work/$1-rtk" ]; then
    rtk_text > "$work/$1-rtk/CLAUDE.md"
    [ -d "$work/$1-rtk/.git" ] && echo CLAUDE.md >> "$work/$1-rtk/.git/info/exclude"
  fi
  return 0
}
for project in $projects; do copies "$project"; done
START='Run these commands with Bash, one per call, one after another, exactly as written:'
END='If an answer is not visible, look it up.'
EXPRESS="$START (1) git log -30 (2) npm ls --all (3) grep -rn \"res.send(\" test (4) ls -la node_modules (5) find . -name \"*.js\" -path \"./test/*\". Then answer briefly: a) hash and subject of the newest commit, b) installed version of mocha, c) installed version of body-parser, d) which line of test/res.send.js first calls res.send(, e) is there a test file for res.jsonp? $END"
GO="$START (1) go test -count=1 -v ./... (2) go doc -all strings (3) ls -la /usr/sbin (4) grep -rn \"func \" --include=\"*.go\" . (5) go list -deps ./... . Then answer briefly: a) did all the tests pass, b) what does strings.Cut return when the separator is not found, c) size in bytes of /usr/sbin/cron, d) which file defines TestParseWindow, e) does the program depend on net/http? $END"
FLASK="$START (1) git log --stat -25 (2) grep -rn \"def test_\" tests (3) git diff --stat 2.3.0 3.0.3 (4) python3 -m pydoc argparse (5) find . -type f -not -path \"./.git/*\". Then answer briefly: a) who wrote the commit 'fix jinja_loader annotation', b) which file defines test_explicit_head, c) how many files changed between 2.3.0 and 3.0.3, d) default value of the exit_on_error argument of ArgumentParser, e) is there a file examples/celery/make_celery.py? $END"
COMMANDER="$START (1) find . -type f -not -path \"./node_modules/*\" -not -path \"./.git/*\" (2) git log --stat -30 (3) npx jest tests/option (4) grep -rn \"addOption\" tests (5) ls -la node_modules . Then answer briefly: a) which files are in the folder lib, b) who made the newest commit and which files it changed, c) how many tests passed, d) on which line of tests/options.choices.test.js is the first addOption, e) is there a folder for the package semver in node_modules? $END"
one() { # project folder, prompt, side, round
  (cd "$work/$1-$3" && RTK_DB_PATH="$work/rtk.db" claude -p "$2" --model "$MODEL" --settings "$work/cfg/$3.json" \
    --setting-sources project --strict-mcp-config --mcp-config "$work/cfg/none.json" --allowedTools Bash Read Grep Glob \
    --max-budget-usd 0.50 --no-session-persistence --output-format stream-json --verbose \
    < /dev/null > "$work/$1-$3-$4.jsonl" 2> "$work/$1-$3-$4.err") || echo "failed: $1 $3 $4"
}
for project in $projects; do
  case $project in express) prompt="$EXPRESS" ;; tersa-src) prompt="$GO" ;; flask) prompt="$FLASK" ;; commander) prompt="$COMMANDER" ;; esac
  for i in $(seq 1 "$N"); do
    for side in $sides; do one "$project" "$prompt" "$side" "$i" & done
    wait
  done
  for side in $sides; do
    cat "$work/$project-$side-"*.jsonl | grep '"type":"result"' | grep -oE '"(num_turns|total_cost_usd)":[0-9.e-]+' |
      awk -F: -v p="$project" -v s="$side" '/turns/ {t+=$2; n++} /cost/ {c+=$2} END {printf "%-10s %-8s average $%.4f · %.1f turns (%d runs)\n", p, s, c/n, t/n, n}'
  done
done
echo "Check the answers too: they are in the \"result\" of each .jsonl"
