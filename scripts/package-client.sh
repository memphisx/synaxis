#!/bin/sh
# Only macOS needs a C compiler targeting GOARCH for openpty.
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
revision=${GITHUB_SHA:-development}
case "$revision" in development) ;; *[!a-fA-F0-9]*) echo 'Invalid build revision' >&2;exit 1;; esac
channel=development
if [ "$revision" != development ]; then channel=stable; fi
cgo=0
if [ "$os" = darwin ]; then cgo=1; fi
CGO_ENABLED="$cgo" go build -trimpath -ldflags="-s -w -X main.buildRevision=$revision -X main.clientChannel=$channel" -o "$tmp/synaxis" .
if [ "$arch" = "$(go env GOHOSTARCH)" ] && [ "$os" = "$(go env GOHOSTOS)" ];then
    test "$("$tmp/synaxis" -update-channel)" = "$channel"
    test "$("$tmp/synaxis" -version)" = "Synaxis $revision"
fi
cp docs/install/archive.md "$tmp/README.md"
tar -czf "$out/synaxis-$os-$arch.tar.gz" -C "$tmp" synaxis README.md
