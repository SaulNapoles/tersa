#!/bin/bash
# Real A/B test: the same task in Claude Code without tersa, with tersa and,
# with RTK=1, with rtk's hook (rtk must be installed).
# Each run uses your Claude plan or API credit.
# Usage: bench/ab.sh [runs_per_side]   (default 3)
# Needs: claude, git, npm and tersa. On Windows, run it from Git Bash.
set -euo pipefail
N="${1:-3}"
MODEL="${MODEL:-sonnet}"
TERSA="${TERSA:-$(command -v tersa || echo "$HOME/.local/bin/tersa")}"
work="$(mktemp -d /tmp/tersa-ab.XXXXXX)"
export TERSA_HOME="$work/tersa-home" # keeps this out of your `tersa stats`
echo "Work directory: $work"
git clone -q --depth 50 https://github.com/expressjs/express.git "$work/express"
(cd "$work/express" && npm install --no-audit --no-fund --silent)
printf '{"mcpServers":{}}' > "$work/none.json"
printf '{"mcpServers":{"tersa":{"command":"%s","args":["mcp"]}}}' "$TERSA" > "$work/tersa.json"
printf '{}' > "$work/settings-off.json"
printf '{"hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"%s hook","timeout":10}]}]}}' "$TERSA" > "$work/settings-on.json"
printf '{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"rtk hook claude"}]}]}}' > "$work/settings-rtk.json"
PROMPT='Run the test suite of this repo. One test fails: find out why and fix the test (the library code is correct) so the whole suite passes, then run the suite again to confirm. Also report how many packages npm ls --all lists and the subjects of the last 3 commits. Be brief.'
TOOLS="Bash Read Edit Grep Glob mcp__tersa__run mcp__tersa__run_batch mcp__tersa__show mcp__tersa__outline"
out="$work/results.csv"
echo "side,run,cost_usd,turns,duration_ms" > "$out"
one() { # $1 = without|with|rtk, $2 = run number
  # each side works in its own copy, so no side sees what another one left
  local repo="$work/$1/express"
  (cd "$repo" && git checkout -q -- . && sed -i.bak "s/assert.strictEqual(app.enabled('foo'), false)/assert.strictEqual(app.enabled('foo'), true)/" test/config.js && rm -f test/config.js.bak)
  local mcp=none.json settings=settings-off.json
  [ "$1" = with ] && settings=settings-on.json
  [ "$1" = with ] && [ -n "${MCP:-}" ] && mcp=tersa.json # like tersa install --mcp
  [ "$1" = rtk ] && settings=settings-rtk.json
  local json
  json="$(cd "$repo" && claude -p "$PROMPT" --model "$MODEL" --output-format stream-json --verbose \
      --setting-sources project --settings "$work/$settings" \
      --strict-mcp-config --mcp-config "$work/$mcp" \
      --allowedTools $TOOLS --max-budget-usd 2 --no-session-persistence < /dev/null 2>"$work/$1-$2.err" | tee "$work/$1-$2.jsonl" | grep '"type":"result"' | tail -1 || true)"
  local cost turns ms
  cost="$(printf '%s' "$json" | grep -o '"total_cost_usd":[0-9.e-]*' | head -1 | cut -d: -f2)"
  turns="$(printf '%s' "$json" | grep -o '"num_turns":[0-9]*' | head -1 | cut -d: -f2)"
  ms="$(printf '%s' "$json" | grep -o '"duration_ms":[0-9]*' | head -1 | cut -d: -f2)"
  echo "$1,$2,${cost:-?},${turns:-?},${ms:-?}" | tee -a "$out"
}
sides="without with"
[ -n "${RTK:-}" ] && sides="$sides rtk"
for side in $sides; do mkdir -p "$work/$side" && cp -R "$work/express" "$work/$side/express"; done
for i in $(seq 1 "$N"); do
  # one at a time: test suites running together disturbed each other
  for side in $sides; do one "$side" "$i"; done
done
echo
awk -F, 'NR>1 && $3!="?" {c[$1]+=$3; t[$1]+=$4; n[$1]++}
  END {l["without"]="without tersa"; l["with"]="with tersa"; l["rtk"]="with rtk";
       for (k in c) printf "%s: average cost $%.4f · %.1f turns on average (%d runs)\n", l[k], c[k]/n[k], t[k]/n[k], n[k];
       if (n["without"] && n["with"]) printf "Cost difference: %+.0f%%\n", 100*(c["with"]/n["with"]-c["without"]/n["without"])/(c["without"]/n["without"])}' "$out"
echo "Results: $out (what Claude did in each run: *.jsonl in the same folder)"
