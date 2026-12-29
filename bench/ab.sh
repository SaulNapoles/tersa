#!/bin/bash
# Real A/B test: the same tasks in Claude Code without tersa, with tersa and,
# with RTK=1, with rtk's hook (rtk must be installed). Two scenarios:
#   long    three commands that end without an error and print a lot, which is
#           what the hook can shorten
#   broken  a failing test to fix: the hook can't change the output of a command
#           that fails, and Claude usually limits the rest by itself
# ONLY=long or ONLY=broken runs a single one.
# Each run uses your Claude plan or API credit.
# Usage: bench/ab.sh [runs_per_side]   (default 3, for each scenario)
# Needs: claude, git, npm and tersa. On Windows, run it from Git Bash.
set -euo pipefail
N="${1:-3}"
scenarios="${ONLY:-long broken}"
for s in $scenarios; do
  case $s in long | broken) ;; *) echo "Unknown scenario: $s (use long or broken)" >&2; exit 2 ;; esac
done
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
LONG='Run these three commands with Bash, one per call, exactly as written, without pipes or redirections: (1) npm test (2) npm ls --all (3) git log --stat -30. Then answer briefly: a) how many tests pass, b) how many packages npm ls --all lists, c) which 3 of those commits touched the most files, how many files each one, and a one-line summary of each. Do not change any file.'
BROKEN='Run the test suite of this repo. One test fails: find out why and fix the test (the library code is correct) so the whole suite passes, then run the suite again to confirm. Also report how many packages npm ls --all lists and the subjects of the last 3 commits. Be brief.'
TOOLS="Bash Read Edit Grep Glob mcp__tersa__run mcp__tersa__run_batch mcp__tersa__show mcp__tersa__outline"
out="$work/results.csv"
echo "scenario,side,run,cost_usd,turns,duration_ms,outputs_cut" > "$out"
cuts() { # how many outputs tersa has shortened so far
  local n
  n="$("$TERSA" stats --project express | sed -n 's/^express: \([0-9]*\) output.*/\1/p')"
  echo "${n:-0}"
}
one() { # $1 = long|broken, $2 = without|with|rtk, $3 = run number
  # each side works in its own copy, so no side sees what another one left
  local repo="$work/$2/express" name="$1-$2-$3" prompt="$LONG"
  git -C "$repo" checkout -q -- .
  if [ "$1" = broken ]; then
    prompt="$BROKEN"
    (cd "$repo" && sed -i.bak "s/assert.strictEqual(app.enabled('foo'), false)/assert.strictEqual(app.enabled('foo'), true)/" test/config.js && rm -f test/config.js.bak)
    # without this check a change in Express would leave nothing to fix
    ! git -C "$repo" diff --quiet || { echo "Could not break test/config.js" >&2; exit 1; }
  fi
  local mcp=none.json settings=settings-off.json
  [ "$2" = with ] && settings=settings-on.json
  [ "$2" = with ] && [ -n "${MCP:-}" ] && mcp=tersa.json # like tersa install --mcp
  [ "$2" = rtk ] && settings=settings-rtk.json
  local json before
  before="$(cuts)"
  json="$(cd "$repo" && claude -p "$prompt" --model "$MODEL" --output-format stream-json --verbose \
      --setting-sources project --settings "$work/$settings" \
      --strict-mcp-config --mcp-config "$work/$mcp" \
      --allowedTools $TOOLS --max-budget-usd 2 --no-session-persistence < /dev/null 2>"$work/$name.err" | tee "$work/$name.jsonl" | grep '"type":"result"' | tail -1 || true)"
  local cost turns ms
  cost="$(printf '%s' "$json" | grep -o '"total_cost_usd":[0-9.e-]*' | head -1 | cut -d: -f2 || true)"
  turns="$(printf '%s' "$json" | grep -o '"num_turns":[0-9]*' | head -1 | cut -d: -f2 || true)"
  ms="$(printf '%s' "$json" | grep -o '"duration_ms":[0-9]*' | head -1 | cut -d: -f2 || true)"
  echo "$1,$2,$3,${cost:-?},${turns:-?},${ms:-?},$(($(cuts) - before))" | tee -a "$out"
}
sides="without with"
[ -n "${RTK:-}" ] && sides="$sides rtk"
for side in $sides; do mkdir -p "$work/$side" && cp -R "$work/express" "$work/$side/express"; done
for scenario in $scenarios; do
  for i in $(seq 1 "$N"); do
    # one at a time: test suites running together disturbed each other
    for side in $sides; do one "$scenario" "$side" "$i"; done
  done
done
for scenario in $scenarios; do
  echo
  echo "Scenario: $scenario"
  awk -F, -v s="$scenario" '$1==s && $4!="?" {c[$2]+=$4; t[$2]+=$5; k[$2]+=$7; n[$2]++}
    END {l["without"]="without tersa"; l["with"]="with tersa"; l["rtk"]="with rtk";
         m=split("without with rtk", order, " ");
         for (i=1; i<=m; i++) {
           x=order[i]; if (!n[x]) continue;
           printf "  %s: average cost $%.4f · %.1f turns on average (%d runs)", l[x], c[x]/n[x], t[x]/n[x], n[x];
           if (x=="with") printf " · %d outputs cut", k[x];
           print ""
         }
         if (n["without"] && n["with"]) printf "  Cost difference: %+.0f%%\n", 100*(c["with"]/n["with"]-c["without"]/n["without"])/(c["without"]/n["without"])}' "$out"
done
echo
echo "Outputs that tersa cut in all the runs (tersa stats --project express):"
"$TERSA" stats --project express
echo
echo "Results: $out"
echo "Check the answers too: they are in the \"result\" of each .jsonl in the same folder"
