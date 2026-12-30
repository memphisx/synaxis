#!/usr/bin/env bash
# Disposable two-replica integration test, independent of Swarm manager mode.
set -euo pipefail
image=${1:?Pass the local control plane image}
baseline=${2:-$image}
group="synaxis-ha-test-$$"
tmp=$(mktemp -d)
client_pid=
cleanup() {
  if [[ -n $client_pid ]]; then kill "$client_pid" 2>/dev/null || true; wait "$client_pid" || true; fi
  for n in gateway a b c d restored db; do docker rm -fv "$group-$n" >/dev/null 2>&1 || true; done
  docker network rm "$group" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/client" .
docker network create "$group" >/dev/null
docker run -d --name "$group-db" --network "$group" --network-alias db -e POSTGRES_PASSWORD=test-only postgres:17-alpine >/dev/null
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
 local n="$1"
 docker run -d --name "$group-$n" --network "$group" --network-alias control-plane --read-only \
  -e SYNAXIS_ADMIN -e SYNAXIS_CLIENTS="desk=$SYNAXIS_KEY,sim=simulated-outbox-key-testing" \
  -e SYNAXIS_MCP_KEYS=desk=desk-mcp-failover-test-only-key \
  -e SYNAXIS_DATABASE_URL "${2:-$image}" >/dev/null
}
start_replica a "$baseline"
start_replica b "$baseline"
probe(){ docker exec "$group-$1" wget -qO- "http://127.0.0.1:8080/$2" >/dev/null; }
wait_for probe a livez
wait_for probe b livez
leader=a; standby=b
if probe b readyz 2>/dev/null; then leader=b; standby=a; fi
probe "$leader" readyz
if probe "$standby" readyz 2>/dev/null; then echo "Two leaders" >&2; exit 1; fi
docker run -d --name "$group-gateway" --network "$group" -p 127.0.0.1::8080 \
 -v "$PWD/deploy/haproxy.cfg:/usr/local/etc/haproxy/haproxy.cfg:ro" haproxy:3.2-alpine >/dev/null
url="http://$(docker port "$group-gateway" 8080/tcp |head -1)"
api(){ curl -fsS --max-time 2 -H "Authorization: Bearer $SYNAXIS_ADMIN" "$url/$@"; }
ready(){ api readyz >/dev/null; }
wait_for ready
HOME="$tmp" "$tmp/client" -client desk -server "$url" -shell >"$tmp/client.log" 2>&1 &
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
if [[ "$baseline" == "$image" ]]; then
 api tasks -d '{"Action":"project","Project":{"Name":"Recovery project","Goal":"Check persistence"}}' >/dev/null
 api api -d "{\"Node\":\"desk\",\"Action\":\"organize\",\"ID\":\"$id\",\"Label\":{\"Title\":\"Retained label\"}}" >/dev/null
fi
start=$(python3 -c 'import time; print(time.monotonic())')
docker kill "$group-$leader" >/dev/null
wait_for probe "$standby" readyz
wait_for ready
python3 -c "import time;print('Gateway available after %.2fs' % (time.monotonic()-$start))"
sync_client '{"Instance":"same-process"}' |grep -Fq "$queued"
sync_client '{"Instance":"same-process","Ack":1}' >/dev/null
api tasks -d '{"Action":"list"}' |grep -q 'Persist this task'
api history |grep -Fq "$id"
wait_for running
# Exercise the start-first path separately. Bring up a replacement, wait
# for standby health and then stop the previous primary using SIGTERM.
start_replica c
wait_for probe c livez
if probe c readyz 2>/dev/null; then echo 'New replica served writes too early' >&2; exit 1; fi
docker stop -t 5 "$group-$standby" >/dev/null
wait_for probe c readyz
wait_for ready
if sync_client '{"Instance":"same-process","Ack":1}' |grep -Fq "$queued";then echo 'Replayed acknowledged command' >&2; exit 1;fi
wait_for running
api history |grep -Fq "$id"
if [[ "$image" != "$baseline" ]]; then
 # Only exercise the schema common to both images during rollback.
 echo "Upgraded from $baseline to $image. Testing rollback."
 api tasks -d '{"Action":"propose","To":"desk","Description":"After upgrade"}' >/dev/null
 start_replica d "$baseline"
 wait_for probe d livez
 if probe d readyz 2>/dev/null; then echo "Rollback replica took over too early" >&2;exit 1;fi
 docker stop -t 5 "$group-c" >/dev/null
 wait_for probe d readyz
 wait_for ready
 wait_for running
 api tasks -d '{"Action":"list"}' | grep -q 'After upgrade'
 api history | grep -Fq "$id"
fi
api api -d "{\"Node\":\"desk\",\"Action\":\"input\",\"ID\":\"$id\",\"Input\":\"exit\\r\"}" >/dev/null
ended(){ api history |grep -F "$id" |grep -q '"Status":"exited"'; }
wait_for ended
# Verify a logical backup through a separate server and database, without
# joining the original gateway pool or dispatching work to the live client.
docker exec "$group-db" pg_dump -U postgres -Fc -t public.synaxis_state postgres >"$tmp/state.dump"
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
if [[ "$baseline" == "$image" ]]; then
 api history |grep -q 'Retained label'
 api tasks -d '{"Action":"list"}' |grep -q 'Recovery project'
fi
echo 'PASS: PostgreSQL backup restored and verified through an isolated control plane.'
echo 'PASS: standby promotion, task and history recovery, live session reconnect and post-failover command.'
