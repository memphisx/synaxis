#!/bin/sh
# Install a previously downloaded release for the current user.
set -eu
dir=${1:-.}
case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo 'Requires Linux or macOS' >&2; exit 1 ;;
esac
case $(uname -m) in
    arm64|aarch64) arch=arm64 ;;
    x86_64|amd64) arch=amd64 ;;
    *) echo 'Unsupported architecture' >&2; exit 1 ;;
esac
archive=synaxis-$os-$arch.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp "$dir/$archive" "$tmp/$archive"
awk -v name="$archive" '$2==name {print $1 "  " name}' "$dir/SHA256SUMS" > "$tmp/check"
(
    cd "$tmp"
    test "$(wc -l < check)" -eq 1 || { echo "Missing or ambiguous checksum for $archive" >&2; exit 1; }
    if command -v sha256sum >/dev/null; then
        sha256sum -c check
    else
        shasum -a 256 -c check
    fi
    tar -xOzf "$archive" synaxis > binary
    test -s binary
)
target=${HOME:?}/.local/bin
mkdir -p "$target"
stage=$(mktemp "$target/.synaxis.XXXXXX")
trap 'rm -rf "$tmp"; rm -f "$stage"' EXIT
install -m 755 "$tmp/binary" "$stage"
mv -f "$stage" "$target/synaxis"
printf 'Installed %s/synaxis. Restart existing clients when their sessions have finished.\n' "$target"
