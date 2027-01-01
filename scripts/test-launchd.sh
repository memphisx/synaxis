#!/bin/bash
# Exercise real launchd with a unique service label and a disposable HOME.
set -euo pipefail
[[ $(uname -s) == Darwin && $(id -u) != 0 ]] || exit 2
root=$(mktemp -d)
domain=gui/$(id -u)
label=org.synaxis.fixture.$$
target=$domain/$label
loaded=0
cleanup() {
  if [[ -n ${helper:-} ]]; then launchctl remove "$helper" 2>/dev/null || true; fi
  if (( loaded )); then launchctl bootout "$target" || return 1; fi
  if [[ -n ${server:-} ]]; then kill "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true; fi
  rm -rf "$root"
}
trap cleanup EXIT
if launchctl print "$target" >/dev/null 2>&1; then exit 1; fi
mkdir -p "$root/src" "$root/.synaxis"
cp *.go go.mod go.sum "$root/src/"
cd "$root/src"
sed -i '' "s/const agentLabel = \"org.synaxis.client\"/const agentLabel = \"$label\"/" service.go
grep -Fq "const agentLabel = \"$label\"" service.go
exe=$root/synaxis
go build -ldflags '-X main.buildRevision=fixture-one' -o "$exe" .
go build -ldflags '-X main.buildRevision=fixture-two' -o "$root/new" .
export HOME=$root PATH=/bin:/usr/bin:/usr/sbin:/sbin
key=$(openssl rand -hex 24)
umask 077
echo "$key" >"$root/.synaxis/client.key"
addr=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print("127.0.0.1:%s"%s.getsockname()[1])')
env -i HOME="$root" PATH="$PATH" SYNAXIS_CLIENTS="desk=$key" SYNAXIS_HISTORY_DIR="$root/data" "$exe" -listen "$addr" &
server=$!
unit="$root/Library/LaunchAgents/$label.plist"
mkdir -p "$(dirname "$unit")"
env -i HOME="$root" PATH="$PATH" "$exe" -service print -client desk -server "http://$addr" -local=false >"$unit"
plutil -insert EnvironmentVariables.HOME -string "$root" "$unit"
# plutil strips the marker comment. Restore it before testing service discovery.
sed -i '' '1a\
<!-- Managed by Synaxis client -->
' "$unit"
launchctl bootstrap "$domain" "$unit"
loaded=1
sleep 2
helper=$label.updater
launchctl submit -l "$helper" -- /usr/bin/env -i HOME="$root" PATH="$PATH" "$exe" update --local "$root/new"
for ((i=0; i<70; i++)); do
  [[ -s "$root/.synaxis/updates/desk/history" ]] && break
  sleep 1
done
"$exe" update history | grep 'fixture-two  successful'
test "$("$exe" -version)" = "Synaxis fixture-two"
"$exe" update rollback
test "$("$exe" -version)" = "Synaxis fixture-one"
"$exe" service restart
"$exe" update history
