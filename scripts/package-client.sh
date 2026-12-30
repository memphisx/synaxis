#!/bin/sh
# Run on the target OS with a C compiler targeting GOARCH for the PTY bindings.
set -eu
os=$(go env GOOS)
arch=$(go env GOARCH)
case "$os/$arch" in
    linux/arm64|linux/amd64|darwin/arm64|darwin/amd64) ;;
    *) echo "Unsupported client target $os/$arch" >&2; exit 1 ;;
esac
out=${1:-.cache/release}
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "$tmp/synaxis" .
cp README.md "$tmp/"
tar -czf "$out/synaxis-$os-$arch.tar.gz" -C "$tmp" synaxis README.md
