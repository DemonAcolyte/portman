#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) echo 'Installer test requires Linux amd64 or arm64' >&2; exit 1 ;;
esac
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT

sh "$root/scripts/package.sh" "$work/release"
PORTMAN_RELEASE_BASE_URL="file://$work/release" PORTMAN_INSTALL_DIR="$work/bin" \
    sh "$root/scripts/install.sh"
"$work/bin/portman" --help > /dev/null

printf 'corrupted archive\n' > "$work/release/portman_linux_${arch}.tar.gz"
if PORTMAN_RELEASE_BASE_URL="file://$work/release" PORTMAN_INSTALL_DIR="$work/corrupt-bin" \
    sh "$root/scripts/install.sh" > /dev/null 2>&1; then
    echo 'Corrupted release unexpectedly installed' >&2
    exit 1
fi
if [ -e "$work/corrupt-bin/portman" ]; then
    echo 'Corrupted release left installed binary' >&2
    exit 1
fi
echo 'Installer passed valid and corrupt archive checks'
