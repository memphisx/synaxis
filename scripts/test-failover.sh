#!/usr/bin/env bash
# Disposable three-replica integration test, independent of Swarm manager mode.
set -euo pipefail
image=${1:?Pass the local control plane image}
baseline=${2:-$image}
group="synaxis-ha-test-$$"
tmp=$(mktemp -d)
client_pid=
cleanup() {
  if [[ $? -ne 0 ]];then for n in a b c d restored;do docker logs "$group-$n" 2>/dev/null || true;done;fi
  if [[ -n $client_pid ]]; then kill "$client_pid" 2>/dev/null || true; wait "$client_pid" || true; fi
  for n in a b c d restored db; do docker rm -fv "$group-$n" >/dev/null 2>&1 || true; done
  docker network rm "$group" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/client" .
docker network create "$group" >/dev/null
docker run -d --name "$group-db" --network "$group" --network-alias db -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=test-only postgres:17-alpine >/dev/null
wait_for(){
  for _ in {1..100}; do
    if "$@" 2>/dev/null; then return; fi
    sleep .2
  done
  echo "Timed out waiting for $1" >&2
  return 1
}
db_ready(){ docker exec "$group-db" pg_isready -h 127.0.0.1 -U postgres >/dev/null; }
wait_for db_ready
docker exec "$group-db" createdb -U postgres concurrency
SYNAXIS_TEST_POSTGRES="postgres://postgres:test-only@$(docker port "$group-db" 5432/tcp | head -1)/concurrency?sslmode=disable" \
 go test -race -count=1 -run '^TestSharedReplicas$' .
export SYNAXIS_DATABASE_URL="postgres://postgres:test-only@db/postgres?sslmode=disable&connect_timeout=4"
mkdir -p "$tmp/seed"
printf '%s' '[{"ID":"old","Tool":"Codex","Profile":"default","Status":"exited","FirstSeen":"2025-01-01T00:00:00Z","Ended":"2025-01-01T00:01:00Z"}]' > "$tmp/seed/desk.json"
import_files(){
 docker run --rm --network "$group" -v "$tmp/seed:/import:ro" -e SYNAXIS_DATABASE_URL "$baseline" -import-state /import
}
import_files
if import_files 2>/dev/null;then echo 'Overwrote populated database' >&2;exit 1;fi
export SYNAXIS_ADMIN=operator-failover-test-only-key SYNAXIS_KEY=desk-failover-test-only-key
start_replica(){
 local n="$1" hostport=""
 if [[ "$n" == a ]]; then hostport=$port;fi
 docker run -d --name "$group-$n" --network "$group" -p "127.0.0.1:$hostport:8080" --read-only \
  -e SYNAXIS_ADMIN -e SYNAXIS_CLIENTS="desk=$SYNAXIS_KEY,sim=simulated-outbox-key-testing" \
  -e SYNAXIS_MCP_KEYS=desk=desk-mcp-failover-test-only-key \
  -e SYNAXIS_DATABASE_URL "${2:-$image}" >/dev/null
}
endpoint(){ echo "http://$(docker port "$group-$1" 8080/tcp |head -1)"; }
probe(){ docker exec "$group-$1" wget -qO- "http://127.0.0.1:8080/$2" >/dev/null; }
port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
initial=$image
if [[ ${SYNAXIS_TEST_ROLLING:-0} == 1 ]];then
 [[ "$baseline" != "$image" ]] || { echo 'Pass a distinct compatible baseline as argument two' >&2; exit 1; }
 initial=$baseline
fi
for n in a b c;do start_replica "$n" "$initial";done
for n in a b c;do wait_for probe "$n" readyz;done
url=$(endpoint b)
api(){ curl -fsS --max-time 2 -H "Authorization: Bearer $SYNAXIS_ADMIN" "$url/$@"; }
ready(){ api readyz >/dev/null; }
wait_for ready
HOME="$tmp" "$tmp/client" -client desk -server "$(endpoint a)" -shell >"$tmp/client.log" 2>&1 &
client_pid=$!
online(){ api api |grep -q '"Online":true'; }
wait_for online
api history |grep -q '"ID":"old"'
api tasks -d '{"Action":"propose","To":"desk","Description":"Persist this task"}' >/dev/null
id=$(api api -d '{"Node":"desk","Action":"start","Tool":"Shell","Profile":"test"}')
running(){ api api |grep -F "$id" |grep -q '"Status":"running"'; }
wait_for running
sync_client(){
 curl -fsS --max-time 2 -H "Authorization: Bearer simulated-outbox-key-testing" "$url/sync/sim" -d "$1"
}
sync_client '{"Instance":"same-process"}' >/dev/null
queued=$(api api -d '{"Node":"sim","Action":"start","Tool":"Codex","Profile":"test"}')
api tasks -d '{"Action":"project","Project":{"Name":"Recovery project","Goal":"Check persistence"}}' >/dev/null
api api -d "{\"Node\":\"desk\",\"Action\":\"organize\",\"ID\":\"$id\",\"Label\":{\"Title\":\"Retained label\"}}" >/dev/null
url=$(endpoint c)
wait_for running
# Keep an unacknowledged command queued throughout the version changes.
if [[ "$initial" != "$image" ]];then
 for version in "$image" "$baseline" "$image";do
  for slot in b c a;do
   url=$(endpoint b)
   if [[ "$slot" == b ]];then url=$(endpoint c);fi
   docker rm -f "$group-$slot" >/dev/null
   ready
   start_replica "$slot" "$version"
   wait_for probe "$slot" readyz
   url=$(endpoint "$slot")
   wait_for online
   wait_for running
   api tasks -d '{"Action":"list"}' |grep -q 'Persist this task'
   api history |grep -Fq "$id"
  done
  echo "All three API replicas running $version"
 done
 url=$(endpoint c)
fi
docker kill "$group-b" >/dev/null
ready
sync_client '{"Instance":"same-process"}' |grep -Fq "$queued"
sync_client '{"Instance":"same-process","Ack":1}' >/dev/null
api tasks -d '{"Action":"list"}' |grep -q 'Persist this task'
api history |grep -Fq "$id"
wait_for running
# Replace the API endpoint and verify the acknowledgement survives.
start_replica d
wait_for probe d readyz
url=$(endpoint d)
if sync_client '{"Instance":"same-process","Ack":1}' |grep -Fq "$queued";then echo 'Replayed acknowledged command' >&2; exit 1;fi
wait_for running
api history |grep -Fq "$id"
# Break the worker socket. Reuse a fixed host port so the same process
# reconnects without changing the server URL or restarting the harness.
docker restart -t 1 "$group-a" >/dev/null
wait_for probe a readyz
api api -d "{\"Node\":\"desk\",\"Action\":\"input\",\"ID\":\"$id\",\"Input\":\"exit\\r\"}" >/dev/null
ended(){ api history |grep -F "$id" |grep -q '"Status":"exited"'; }
wait_for ended
# Verify a logical backup through a separate server and database, without
# joining the original deployment or dispatching work to the live client.
docker exec "$group-db" pg_dump -U postgres -Fc --no-unlogged-table-data postgres >"$tmp/state.dump"
docker exec "$group-db" createdb -U postgres recovery
docker exec -i "$group-db" pg_restore --exit-on-error --no-owner -U postgres -d recovery <"$tmp/state.dump"
export SYNAXIS_DATABASE_URL="postgres://postgres:test-only@db/recovery?sslmode=disable&connect_timeout=4"
docker run -d --name "$group-restored" --network "$group" --read-only -p 127.0.0.1::8080 \
 -e SYNAXIS_ADMIN -e SYNAXIS_CLIENTS="desk=$SYNAXIS_KEY" \
 -e SYNAXIS_MCP_KEYS=desk=desk-mcp-failover-test-only-key \
 -e SYNAXIS_DATABASE_URL "$image" >/dev/null
url="http://$(docker port "$group-restored" 8080/tcp |head -1)"
wait_for ready
ended
api tasks -d '{"Action":"list"}' |grep -q 'Persist this task'
api history |grep -q 'Retained label'
api tasks -d '{"Action":"list"}' |grep -q 'Recovery project'
echo 'PASS: PostgreSQL backup restored and verified through an isolated control plane.'
echo 'PASS: three active replicas, task and history recovery, live session reconnect and post-failover command.'
