#!/usr/bin/env bash
# Start a loopback-only test hub and a client whose PATH contains a fake CLI.
set -euo pipefail
tmp=$(mktemp -d)
client=
daemon=
reviewer=
unset SYNAXIS_API_PROFILES SYNAXIS_GIT_SOURCES SYNAXIS_FIXTURE_REVIEW_REPO SYNAXIS_FIXTURE_START
servers=()
database=
cleanup(){
 for pid in "$daemon" "$client" "$reviewer" "${servers[@]-}"; do
  if [[ -n $pid ]]; then kill "$pid" 2>/dev/null || true;wait "$pid" || true;fi
 done
 if [[ -n $database ]];then docker rm -fv "$database" >/dev/null || true;fi
 rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/native" .
go build -o "$tmp/daemon" tests/browser/codex-daemon.go
mkdir -p "$tmp/.codex/app-server-control"
ln -s "$tmp/mock.sock" "$tmp/.codex/app-server-control/app-server-control.sock"
"$tmp/daemon" "$tmp/mock.sock" &
daemon=$!
unset SYNAXIS_WEB_PUSH_CONTACT_FILE
export SYNAXIS_WEB_PUSH_CONTACT=https://example.invalid/contact
unset SYNAXIS_ADMIN SYNAXIS_CLUSTER_KEY_FILE SYNAXIS_EXIT_WEBHOOK SYNAXIS_EXIT_WEBHOOK_FILE
export SYNAXIS_CLUSTER_KEY=test-only-cache-key-12345678 SYNAXIS_CLIENTS=Atlas=test-only-client-123456789 SYNAXIS_HISTORY_DIR="$tmp/data"
export SYNAXIS_MCP_KEYS=Atlas=test-only-mcp-1234567890123
unset SYNAXIS_ADMIN_FILE SYNAXIS_CLIENTS_FILE SYNAXIS_DATABASE_URL SYNAXIS_DATABASE_URL_FILE SYNAXIS_PUSHOVER_TOKEN SYNAXIS_PUSHOVER_USER SYNAXIS_MCP_KEYS_FILE SYNAXIS_HISTORY_DIR_FILE SYNAXIS_PUSHOVER_TOKEN_FILE SYNAXIS_PUSHOVER_USER_FILE SYNAXIS_CGROUP_ROOT
cat >"$tmp/codex" <<'FAKE'
#!/bin/sh
if [ "$1" = --version ]; then echo 'Codex 1.2.3';exit 0;fi
if [ "$1" = --remote ] && [ "$2" = unix:// ] && [ "$3" = resume ] && [ "$CODEX_HOME" -ef "$HOME/.codex" ];then echo "Joined $4";exit 0;fi
if [ "$*" = 'login --device-auth' ];then
 echo 'https://auth.openai.com/codex/device'
 read -r answer
 exit 1
fi
if [ "$1" = login ] && [ "$2" = status ];then echo 'private status output';exit 0;fi
if [ "$1" = resume ] && [ "$#" -eq 1 ] && [ "$CODEX_HOME" -ef "$HOME/.codex" ];then echo 'Picker ready';read -r line;exit 0;fi
case "$*" in
 *"Write one short plain-text sentence"*)
 echo '{"type":"item.completed","item":{"type":"agent_message","text":"A fixture for testing imported project summaries."}}'
 exit 0;;
esac
if [ "$#" -eq 0 ];then echo 'Ready';read -r line;exit 0;fi
test -f .git || exit 2
case "$PWD" in
 *-dry-run)
  echo '{"type":"item.completed","item":{"type":"agent_message","text":"Dry run complete"}}'
  exit 0;;
 *-implementation)
  test "$(cat fixture.txt)" = original || exit 2
  echo "committed stage" > fixture.txt
  git -c user.name=Fixture -c user.email=test@example.invalid -c core.hooksPath=/dev/null -c commit.gpgsign=false commit -qam "Implement fixture" || exit 3
  echo '{"type":"item.completed","item":{"type":"agent_message","text":"Implementation committed"}}'
  exit 0;;
 *-independent-review)
  test "$(cat fixture.txt)" = "committed stage" || exit 4
  echo '{"type":"item.completed","item":{"type":"agent_message","text":"Verified published commit"}}'
  exit 0;;
esac
thread=01912345-aaaa-4444-bbbb-123456789012
if [ "$2" = resume ]; then
  test "$3" = --json && test "$4" = -- && test "$5" = "$thread" && test "$6" = "Task:
Explain why" || exit 1
  echo '{"type":"thread.started","thread_id":"01912345-aaaa-4444-bbbb-123456789012"}'
  echo '{"type":"item.completed","item":{"type":"agent_message","text":"The assertions passed."}}'
  exit 0
fi
test "$1" = exec && test "$2" = --json || exit 1
test "$(cat fixture.txt)" = original || exit 2
echo reviewed > fixture.txt
echo '{"type":"thread.started","thread_id":"01912345-aaaa-4444-bbbb-123456789012"}'
echo '{"type":"item.completed","item":{"type":"command_execution","status":"completed","command":"go test ./...","aggregated_output":"ok"}}'
printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"## Review\n\n**All tests passed.**\n\n```diff\n-old\n+new\n```\n\n```html\n<button onclick=\"this.textContent=42\">Answer</button>\n```\n\n![remote](https://example.invalid/pixel)\n\n<script>bad()</script>"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":120,"output_tokens":34}}'
FAKE
cat >"$tmp/hermes" <<'FAKE'
#!/bin/sh
if [ "$1" = --version ]; then echo 'Hermes 1.2.3'; exit 0; fi
if [ "$1 $2" = "usage --help" ]; then echo 'usage: hermes usage [--json]'; exit 0; fi
if [ "$1 $2" = "usage --json" ]; then echo '{"windows":[{"label":"Weekly","used_percent":32}],"details":["private provider plan"]}'; exit 0; fi
if [ "$2" = --help ]; then echo '--format stream-json --resume --usage-file'; exit 0; fi
test -d 'Review project/.git' || exit 2
if [ "$*" = 'chat --resume 20261230_120000_ab1234' ]; then echo 'Interactive review';exit 0;fi
test "$1 $2 $3 $4" = 'chat --oneshot --format stream-json' || exit 1
shift 4
reply="First reply"
if [ "$1" = --resume ]; then
  test "$2" = 20261230_120000_ab1234 || exit 1
  reply="Second reply"
  shift 2
fi
test "$1" = --usage-file && test "$3" = --query || exit 1
echo '{"estimated_cost_usd":0.025}' > "$2"
echo '{"type":"tool_use","name":"read_file","input":{"path":"README.md"}}'
echo '{"type":"tool_result","name":"read_file","output":"sample"}'
echo "{\"type\":\"text\",\"text\":\"$reply\"}"
echo "{\"type\":\"result\",\"session_id\":\"20261230_120000_ab1234\",\"text\":\"$reply\",\"exit_code\":0,\"tokens\":{\"input\":5,\"output\":3}}"
FAKE
cat >"$tmp/claude" <<'FAKE'
#!/bin/sh
if [ "$1" = --version ];then echo "Claude Code 2.0.0";exit 0;fi
if [ "$1" = --help ];then printf '%s\n' "--model <model> alias 'fixture-model'" "--effort <level> (low, medium, high, xhigh, max)" "--include-partial-messages" "--input-format <format> stream-json";exit 0;fi
if [ "$*" = 'auth status' ];then test -f "$CLAUDE_CONFIG_DIR/fixture-ready";exit $?;fi
if [ "$*" = 'auth login' ];then
 echo 'https://claude.ai/oauth/authorize?fixture=sample'
 read -r answer
 test "$answer" = demo-reply || exit 1
 touch "$CLAUDE_CONFIG_DIR/fixture-ready"
 exit $?
fi
test "$1" = --settings || exit 1
case "$2" in *PermissionRequest*) ;; *) exit 2;; esac
test "$3" = --include-partial-messages || exit 5
case "$*" in *"--input-format stream-json"*)
 IFS= read -r turn || exit 6
 case "$turn" in *'"media_type":"image/jpeg"'*'hello fixture'*'Run tests'*) ;; *) exit 7;; esac ;;
 *) exit 8;;
esac
echo '{"type":"system","subtype":"init","model":"demo","slash_commands":["context","project:check","exit"],"terminal_slash_commands":["exit"]}'
echo '{"type":"system","subtype":"task_started","task_id":"one","is_backgrounded":true,"description":"Checking files"}'
echo '{"type":"assistant","context_usage":{"total_tokens":4200,"raw_max_tokens":10000}}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Waiting for review"}}}'
decision=$(echo '{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"go test ./..."},"cwd":"/project"}' | native -permission-hook)
case "$decision" in *'"behavior":"allow"'*) ;; *) exit 3;; esac
decision=$(echo '{"hook_event_name":"PermissionRequest","tool_name":"Edit","tool_input":{"file_path":"README.md"},"cwd":"/project"}' | native -permission-hook)
case "$decision" in *'"behavior":"deny"'*) ;; *) exit 4;; esac
echo '{"type":"result","result":"Decisions received","session_id":"01912345-aaaa-4444-bbbb-123456789012"}'
FAKE
chmod +x "$tmp/codex" "$tmp/hermes" "$tmp/claude"
ports=(29319)
worker_port=29319
if [[ ${SYNAXIS_TEST_REPLICAS:-0} == 1 ]]; then
 database=$(docker run -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=fixture-only postgres:17-alpine)
 for _ in {1..100};do
  if docker exec "$database" pg_isready -h 127.0.0.1 -U postgres >/dev/null;then break;fi
  sleep .2
 done
 export SYNAXIS_DATABASE_URL="postgres://postgres:fixture-only@$(docker port "$database" 5432/tcp |head -1)/postgres?sslmode=disable"
 ports+=(29320 29321)
 worker_port=29320
 SYNAXIS_CLIENTS+=,Zephyr=test-only-second-client-123456789
 SYNAXIS_MCP_KEYS+=,Zephyr=test-only-second-mcp-123456789
fi
for port in "${ports[@]}";do
 if curl -s --max-time 1 "http://127.0.0.1:$port/readyz" >/dev/null;then
  echo "Browser fixture port $port already in use" >&2
  exit 1
 fi
 "$tmp/native" -listen "127.0.0.1:$port" &
 servers+=("$!")
done
for port in "${ports[@]}";do
 for _ in {1..40};do
  if curl -fsS "http://127.0.0.1:$port/readyz" >/dev/null 2>&1;then break;fi
  sleep .2
 done
 curl -fsS "http://127.0.0.1:$port/readyz" >/dev/null
done
for pid in "${servers[@]}";do kill -0 "$pid";done
unset SYNAXIS_DATABASE_URL
repo="$tmp/work/Review project"
mkdir -p "$repo"
git -C "$repo" init -q -b main
echo original > "$repo/fixture.txt"
git -C "$repo" add fixture.txt
git -C "$repo" -c core.hooksPath=/dev/null -c commit.gpgsign=false -c user.name=Fixture -c user.email=test@example.invalid commit -qm "Initial fixture"
git -C "$repo" branch preview
echo modified > "$repo/fixture.txt"
gitpath=$(dirname "$(command -v git)")
export SYNAXIS_FIXTURE_ATLAS="$tmp/start-atlas"
(
 while [[ ! -e "$SYNAXIS_FIXTURE_ATLAS" ]];do sleep .2;done
 export SYNAXIS_API_PROFILES="$SYNAXIS_FIXTURE_ATLAS.json"
 export SYNAXIS_PROFILE_PRESETS_FILE="$tmp/presets.json"
 echo '{"docs-server":{"Tool":"Codex","MCP":"/usr/bin/true"},"review-mode":{"Tool":"Codex","Env":{"TZ":"UTC"}}}' > "$SYNAXIS_PROFILE_PRESETS_FILE"
 chmod 600 "$SYNAXIS_PROFILE_PRESETS_FILE"
 export SYNAXIS_GIT_REMOTES='{"demo":"https://example.invalid/demo.git"}'
 export SYNAXIS_CHAT_RESTORE=1 SYNAXIS_CHAT_FILES=1 SYNAXIS_WORKSPACE_GIT=worktree SYNAXIS_WORKSPACE_STRICT=1 SYNAXIS_WORKSPACE_ROOT="$tmp/work" HOME="$tmp" PATH="$tmp:/bin:/usr/bin:$gitpath" SYNAXIS_KEY=test-only-client-123456789
 mkdir -p "$HOME/.codex"
 "$tmp/native" -client Atlas -server "http://127.0.0.1:$worker_port" -link codex fixture
 exec "$tmp/native" -client Atlas -server "http://127.0.0.1:$worker_port"
) &
client=$!
if [[ ${SYNAXIS_TEST_REPLICAS:-0} == 1 ]]; then
 # The reviewer must import the later commit into an independent object store.
 review="$tmp/review-home/repositories/Review copy"
 mkdir -p "$(dirname "$review")"
 git -c core.hooksPath=/dev/null clone -q --no-hardlinks "$repo" "$review"
 export SYNAXIS_FIXTURE_REVIEW_REPO="$(cd "$review" && pwd -P)"
 nodebin=$(command -v node)
 export SYNAXIS_FIXTURE_START="$tmp/start-reviewer"
 (
  while [[ ! -e "$SYNAXIS_FIXTURE_START" ]];do sleep .2;done
  export SYNAXIS_CHAT_FILES=1 SYNAXIS_WORKSPACE_GIT=worktree SYNAXIS_WORKSPACE_STRICT=1 SYNAXIS_WORKSPACE_ROOT="$tmp/review-home/repositories"
  export HOME="$tmp/review-home" PATH="$tmp:/bin:/usr/bin:$gitpath" SYNAXIS_KEY=test-only-second-client-123456789
  SYNAXIS_GIT_SOURCES=$("$nodebin" -e 'console.log(JSON.stringify({[process.argv[1]]:process.argv[2]}))' "$SYNAXIS_FIXTURE_REVIEW_REPO" "$(cd "$repo" && pwd -P)")
  export SYNAXIS_GIT_SOURCES
  exec "$tmp/native" -client Zephyr -server http://127.0.0.1:29321
 ) &
 reviewer=$!
fi
atlasMCP=${SYNAXIS_MCP_KEYS%%,*}
curl -fsS -H "Authorization: Bearer ${atlasMCP#*=}" -d '{"Action":"ask","Description":"Which build?","Choices":["Debug","Release"]}' http://127.0.0.1:29319/tasks/Atlas >/dev/null
mkdir -p "$tmp/pair-home"
SYNAXIS_FIXTURE_BINARY="$tmp/native" SYNAXIS_FIXTURE_PAIR_HOME="$tmp/pair-home" node tests/browser/check.js
