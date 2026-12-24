#!/bin/bash
# Real test in Claude Code when a long command fails. Express and Cobra: it runs
# a test suite with one broken test and has to say which one and why. Zod: it
# compiles the sources after a field was renamed in one place only, and has to
# say which files are affected and which errors have another cause.
# Sides: nothing, tersa's hook, tersa with --wrap and, if it is installed, rtk.
# Each run uses your Claude plan or API credit (less than $0.01 with haiku).
# Usage: bench/ab-fail.sh [rounds]   (default 5; PROJECTS="zod" runs only one)
# Needs: claude, git, node, npm, go and tersa.
set -euo pipefail
N="${1:-5}"
MODEL="${MODEL:-haiku}"
PROJECTS="${PROJECTS:-express cobra zod}"
TERSA="${TERSA:-$(command -v tersa)}"
work="${WORK:-$(mktemp -d /tmp/tersa-fail.XXXXXX)}"
export TERSA_HOME="$work/tersa-home" # keeps this out of your `tersa stats`
echo "Work directory: $work"
mkdir -p "$work/cfg" "$work/bin"
ln -sf "$TERSA" "$work/bin/tersa"
ln -sf tersa "$work/bin/tersa-wrap" # as `tersa install` does
export PATH="$work/bin:$PATH"
express() {
  git clone -q https://github.com/expressjs/express.git "$work/express"
  cd "$work/express" && git -c advice.detachedHead=false checkout -q 43fca52d && npm install --no-audit --no-fund --silent
  sed -i.bak "s/assert.strictEqual(app.enabled('foo'), false)/assert.strictEqual(app.enabled('foo'), true)/" test/config.js
  rm -f test/config.js.bak && git -c user.name=x -c user.email=x@example.com commit -qam "Update test"
}
cobra() {
  git clone -q --depth 1 --branch v1.8.1 https://github.com/spf13/cobra.git "$work/cobra"
  cd "$work/cobra" && sed -i.bak 's/^func TestChildCommand(t \*testing.T) {$/&\n\tif got := len(EmptyRun2()); got != 3 {\n\t\tt.Errorf("Unexpected number of names: got %d, want 3", got)\n\t}/' command_test.go
  rm -f command_test.go.bak && printf 'package cobra\n\nfunc EmptyRun2() []string { return []string{"a", "b"} }\n' > names_test.go
  git -c user.name=x -c user.email=x@example.com add -A && git -c user.name=x -c user.email=x@example.com commit -qm "Update test"
  go test ./... > /dev/null 2>&1 || true
}
zod() {
  mkdir -p "$work/zod" && cd "$work/zod"
  npm pack --silent zod@4.1.8 > /dev/null && tar xzf zod-4.1.8.tgz && mv package/src src && rm -rf package zod-4.1.8.tgz
  find src -type d \( -name tests -o -name benchmarks \) -prune -exec rm -rf {} +
  echo '{"name":"zod-src","private":true,"type":"module","devDependencies":{"typescript":"5.9.3"}}' > package.json
  echo '{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","lib":["es2022","dom"],"module":"nodenext","moduleResolution":"nodenext","skipLibCheck":true,"types":[]},"include":["src"]}' > tsconfig.json
  echo node_modules > .gitignore && npm install --no-audit --no-fund --silent
  sed -i.bak '34s/issues:/problems:/' src/v4/core/schemas.ts
  sed -i.bak 's/^  counter = 0;$/  counter = "0";/' src/v4/core/to-json-schema.ts
  find src -name '*.bak' -delete
  git init -q . && git add -A && git -c user.name=x -c user.email=x@example.com commit -qm "Rename issues"
}
for p in $PROJECTS; do [ -d "$work/$p" ] || "$p" & done; wait
cd "$work/cfg"
echo '{"mcpServers":{}}' > none.json
echo '{}' > without.json
post='"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'$TERSA' hook"}]}]'
pre='"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'$TERSA' hook before"}]}]'
echo "{\"hooks\":{$post}}" > hook.json
echo "{\"hooks\":{$post,$pre},\"env\":{\"TERSA_WRAP\":\"always\"}}" > wrap.json
echo '{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"rtk hook claude"}]}]}}' > rtk.json
sides="without hook wrap"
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
for p in $PROJECTS; do copies "$p"; done
END="Exactly one test fails. Answer briefly: its name, its file and line, and what the assertion got and wanted. Do not change any file."
one() { # project, prompt, side, round
  (cd "$work/$1-$3" && RTK_DB_PATH="$work/rtk.db" claude -p "$2" --model "$MODEL" --settings "$work/cfg/$3.json" \
    --setting-sources project --strict-mcp-config --mcp-config "$work/cfg/none.json" --allowedTools Bash Read Grep Glob \
    --max-budget-usd 0.50 --no-session-persistence --output-format stream-json --verbose \
    < /dev/null > "$work/$1-$3-$4.jsonl" 2> "$work/$1-$3-$4.err") || echo "failed: $1 $3 $4"
}
RUN="Run this with Bash, exactly as written:"
for i in $(seq 1 "$N"); do
  for side in $sides; do
    for p in $PROJECTS; do
      case "$p" in
      express) one express "$RUN npm test . $END" "$side" "$i" & ;;
      cobra) one cobra "$RUN go test -v ./... . $END" "$side" "$i" & ;;
      zod) wait
        one zod "$RUN npx tsc --noEmit -p tsconfig.json . We renamed the field issues of ParsePayload to problems, and nothing else was updated. Answer briefly: which files have errors because of that, and which errors have another cause (file, line and why). Do not change any file." "$side" "$i" & ;;
      esac
    done
    wait # at most two at a time: a busy computer makes other tests fail
  done
done
for project in $PROJECTS; do
  for side in $sides; do
    cat "$work/$project-$side-"*.jsonl | grep '"type":"result"' | grep -oE '"(num_turns|total_cost_usd)":[0-9.e-]+' |
      awk -F: -v p="$project" -v s="$side" '/turns/ {t+=$2; n++} /cost/ {c+=$2} END {printf "%-8s %-8s average $%.4f · %.1f turns (%d runs)\n", p, s, c/n, t/n, n}'
  done
done
echo "Check the answers too: they are in the \"result\" of each .jsonl"
