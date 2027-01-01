#!/bin/bash
# No host service changes. QEMU runs a disposable Ubuntu ARM64 guest with
# real systemd and only a loopback interface.
set -euo pipefail
d=$(mktemp -d)
guest=synaxis-drill-guest-$$
runner=synaxis-drill-runner-$$
cleanup() {
  if [[ -n ${base:-} ]]; then docker rm "$base" >/dev/null; fi
  docker image rm "$guest" "$runner" >/dev/null 2>&1 || true
  rm -rf "$d"
}
trap cleanup EXIT
cp tests/systemd/{test,run} "$d/"
export CGO_ENABLED=0 GOOS=linux GOARCH=arm64
case $# in
  0) go build -ldflags '-s -w -X main.buildRevision=fixture-one' -o "$d/synaxis" . ;;
  1) cp "$1" "$d/synaxis" ;;
  *) echo 'usage: scripts/test-systemd.sh [trusted-linux-arm64-client]' >&2; exit 2 ;;
esac
go build -ldflags '-s -w -X main.buildRevision=fixture-two' -o "$d/new" .
docker build --platform linux/arm64 --target guest -t "$guest" tests/systemd
docker build --platform linux/arm64 --target runner -t "$runner" tests/systemd
base=$(docker create --platform linux/arm64 "$guest")
docker export "$base" | docker run --platform linux/arm64 --network none --rm -i \
  -v "$d:/drill:ro" "$runner" bash /drill/run | tee "$d/output"
grep -q SYNAXIS-DRILL-PASS "$d/output"
