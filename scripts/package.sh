#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
output=${1:-"$root/dist"}
mkdir -p "$output"
output=$(CDPATH= cd -- "$output" && pwd)
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT

cd "$root"
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$work/portman" .
    tar -czf "$output/portman_linux_${arch}.tar.gz" -C "$work" portman
done

(
    cd "$output"
    sha256sum portman_linux_amd64.tar.gz portman_linux_arm64.tar.gz > checksums.txt
)
