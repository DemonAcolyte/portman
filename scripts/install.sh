#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then
    echo "Usage: sh install.sh [version]" >&2
    exit 2
fi

if [ "$(uname -s)" != Linux ]; then
    echo "portman supports Linux only" >&2
    exit 1
fi

case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

version=${1:-latest}
case "$version" in
    latest) release_url="https://github.com/DemonAcolyte/portman/releases/latest/download" ;;
    v[0-9]*) release_url="https://github.com/DemonAcolyte/portman/releases/download/$version" ;;
    *) echo "Expected version like v1.0.0 or latest" >&2; exit 2 ;;
esac

# For offline testing with local release fixtures. Normal installs use GitHub.
release_url=${PORTMAN_RELEASE_BASE_URL:-$release_url}
archive="portman_linux_${arch}.tar.gz"
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT

curl -fsSL -o "$work/$archive" "$release_url/$archive"
curl -fsSL -o "$work/checksums.txt" "$release_url/checksums.txt"
awk -v archive="$archive" '
    $2 == archive && length($1) == 64 && $1 ~ /^[[:xdigit:]]+$/ { print; count++ }
    END { if (count != 1) exit 1 }
' "$work/checksums.txt" > "$work/selected.sha256"
(
    cd "$work"
    sha256sum -c selected.sha256
)

tar -xzf "$work/$archive" -C "$work" portman
install_dir=${PORTMAN_INSTALL_DIR:-"$HOME/.local/bin"}
mkdir -p "$install_dir"
install -m 0755 "$work/portman" "$install_dir/portman"
printf 'Installed portman to %s/portman\n' "$install_dir"
case ":$PATH:" in
    *":$install_dir:"*) ;;
    *) printf 'Add %s to PATH to run portman from any directory.\n' "$install_dir" ;;
esac
