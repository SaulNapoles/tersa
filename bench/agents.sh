#!/bin/bash
# Installs tersa in the real Claude Code, Codex, Gemini CLI, OpenCode,
# Antigravity CLI and Copilot CLI, in temporary folders, and prints what the
# model gets back when a command runs. A fake model server on this computer
# answers, so it needs no account and costs nothing. Your own agent settings
# are not touched.
# Usage: bench/agents.sh FOLDER "COMMAND" [fact ...]
#   FOLDER is a git repository; each fact is a text to look for in the result.
#   Choose a command that doesn't open ports: Codex's sandbox blocks them.
# ONLY="codex gemini" tests some agents, SIDES="tersa" only one side, and JOBS=2
# runs two at a time (a busy computer can break tests). The first time OpenCode
# starts with a new folder it downloads packages, which can take minutes:
# OPENCODE_SEED is an opencode config folder where it already did (such as
# ~/.config/opencode).
# Needs: python3, tersa, and the agents in the PATH or in AGENTS (a bin folder).
# If rtk is installed, it is measured too.
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$1" && pwd)"; cmd="$2"; shift 2
TERSA="${TERSA:-$(command -v tersa)}"
[ -n "${AGENTS:-}" ] && export PATH="$AGENTS:$PATH"
# an agent that runs this script leaves variables that change the others
for v in $(env | cut -d= -f1 | grep -E '^(CLAUDE|AI_AGENT|ANTHROPIC_|GEMINI_|CODEX_|TERSA_|RTK_)'); do unset "$v"; done
work="$(mktemp -d "${TMPDIR:-/tmp}/tersa-agents.XXXXXX")"
mkdir -p "$work/bin"; ln -s "$TERSA" "$work/bin/tersa"; export PATH="$work/bin:$PATH"
limit() { # seconds, command: kills it with everything it started
  perl -e '$t = shift; $p = fork // die; if (!$p) { setpgrp; exec @ARGV } $SIG{ALRM} = sub { kill KILL => -$p }; alarm $t; waitpid $p, 0; exit($? >> 8)' "$@"
}
one() { # agent, side, port
  local h="$work/$1-$2" port="$3" url="http://127.0.0.1:$3"
  mkdir -p "$h/tmp"
  export HOME="$h" TMPDIR="$h/tmp" TERSA_HOME="$h/tersa" CODEX_HOME="$h/.codex" XDG_CONFIG_HOME="$h/.config" RTK_DB_PATH="$h/rtk.db"
  case "$1" in
  claude) echo '{"hasCompletedOnboarding":true}' > "$h/.claude.json" ;;
  codex) mkdir -p "$h/.codex"; cat > "$h/.codex/config.toml" <<C
model = "mock"
model_provider = "mock"
approval_policy = "never"
sandbox_mode = "${SANDBOX:-workspace-write}"
[model_providers.mock]
name = "mock"
base_url = "$url/v1"
wire_api = "responses"
env_key = "MOCK_KEY"
C
    ;;
  gemini) mkdir -p "$h/.gemini"; echo '{"security":{"auth":{"selectedType":"gemini-api-key"}},"privacy":{"usageStatisticsEnabled":false}}' > "$h/.gemini/settings.json" ;;
  opencode) mkdir -p "$h/.config/opencode"
    if [ -n "${OPENCODE_SEED:-}" ]; then cp -R "$OPENCODE_SEED"/{node_modules,package*.json,bun.lock*} "$h/.config/opencode/" 2>/dev/null; fi
    cat > "$h/.config/opencode/opencode.json" <<C
{"autoupdate":false,"share":"disabled","model":"mock/m","small_model":"mock/m","permission":{"bash":"allow"},"provider":{"mock":{"npm":"@ai-sdk/openai-compatible","name":"mock","options":{"baseURL":"$url/v1","apiKey":"x"},"models":{"m":{"name":"m","limit":{"context":200000,"output":8000}}}}}}
C
    ;;
  antigravity) mkdir -p "$h/.gemini/antigravity-cli"
    echo '{"modelProvider":"gemini","enableTelemetry":false}' > "$h/.gemini/antigravity-cli/settings.json" ;;
  copilot) mkdir -p "$h/.copilot" ;;
  esac
  case "$2" in
  tersa) "$TERSA" install --agent "$1" ;;
  wrap) "$TERSA" install --agent "$1" --wrap ;;
  rtk) case "$1" in
    claude) rtk init -g --auto-patch ;;
    codex) rtk init -g --codex ;;
    gemini) rtk init -g --gemini --auto-patch ;;
    opencode) rtk init -g --opencode --auto-patch ;;
    antigravity) rtk init -g --agent antigravity --auto-patch ;;
    copilot) rtk init -g --copilot --auto-patch ;;
    esac ;;
  esac > "$h/install.txt" 2>&1 < /dev/null
  python3 -I "$here/mockmodel.py" "$port" "$cmd" "$h/log.jsonl" 2> "$h/server.err" &
  local server=$!
  sleep 1
  cd "$repo"
  case "$1" in
  claude) ANTHROPIC_API_KEY=x ANTHROPIC_BASE_URL="$url" CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 limit 55 claude --model claude-haiku-5-5 --dangerously-skip-permissions -p "go" ;;
  codex) MOCK_KEY=x limit 55 codex exec --skip-git-repo-check --dangerously-bypass-hook-trust "go" ;;
  gemini) GEMINI_API_KEY=x GOOGLE_GEMINI_BASE_URL="$url" limit 55 gemini -m gemini-2.5-flash --skip-trust --approval-mode yolo -p "go" ;;
  opencode) limit 120 opencode run "go" ;;
  antigravity) GEMINI_API_KEY=x GOOGLE_GEMINI_BASE_URL="$url" limit 55 agy --dangerously-skip-permissions --no-server --print-timeout 50s -p "go" ;;
  copilot) COPILOT_OFFLINE=true COPILOT_PROVIDER_BASE_URL="$url/v1" COPILOT_PROVIDER_API_KEY=x COPILOT_MODEL=mock limit 55 copilot --allow-all --no-auto-update -p "go" ;;
  esac < /dev/null > "$h/out.txt" 2>&1
  kill $server
}
port="${PORT:-8930}"; running=0
for a in ${ONLY:-claude codex gemini opencode antigravity copilot}; do
  program="$a"; [ "$a" = antigravity ] && program=agy
  command -v "$program" > /dev/null || { echo "$a is not installed: skipped"; continue; }
  sides="without tersa"; [ "$a" = claude ] && sides="$sides wrap"
  command -v rtk > /dev/null && sides="$sides rtk"
  for s in ${SIDES:-$sides}; do
    port=$((port + 1)); (one "$a" "$s" "$port") &
    running=$((running + 1)); [ "$running" -ge "${JOBS:-1}" ] && { wait; running=0; }
  done
done
wait
python3 -I - "$work" "$@" <<'P'
import json, os, sys
work, facts = sys.argv[1], sys.argv[2:]
print(f"{'agent':12}{'side':10}{'characters':>11}  facts  exit code visible")
for d in sorted(os.listdir(work)):
    if '-' not in d: continue
    a, side = d.split('-'); text = None
    try:
        for l in open(f'{work}/{d}/log.jsonl'):
            x = json.loads(l)
            if x['kind'] == 'result': text = x['data'] if isinstance(x['data'], str) else json.dumps(x['data'], ensure_ascii=False)
    except FileNotFoundError: pass
    if text is None: print(f'{a:12}{side:10}  no result, see {work}/{d}/out.txt'); continue
    seen = any(s in text for s in ('exited with code', 'Exit Code:', 'exit code', 'Exit code'))
    print(f"{a:12}{side:10}{len(text):>11}  {sum(f in text for f in facts)}/{len(facts)}    {'yes' if seen else 'no'}")
P
echo "Details: $work"
