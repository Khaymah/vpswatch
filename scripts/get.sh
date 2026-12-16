#!/bin/sh
set -eu

REPO=${VPSWATCH_REPO:-Khaymah/vpswatch}
VERSION=${VPSWATCH_VERSION:-latest}
RELEASE_KEY='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBLXE/w/YzXrTqjT9rJ4Y1CC0p8pSRX6+cSvXbb8dekn'
BIN_DIR=${VPSWATCH_BIN_DIR:-$HOME/.local/bin}

die() {
	echo "vpswatch: $*" >&2
	exit 1
}

latest_release() {
	fetch "https://api.github.com/repos/$REPO/releases?per_page=30" "$1"
	tags=$(tr ',' '\n' <"$1" | sed -n 's/^[[{ ]*"tag_name": *"\([^"]*\)".*/\1/p')
	printf '%s\n' "$tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n1 | grep . ||
		printf '%s\n' "$tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$' | head -n1 || true
}

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		die "curl or wget is required"
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

case "$(uname -s)" in
Linux) OS=linux ;;
Darwin) OS=darwin ;;
*) die "this script is for macOS and Linux; on Windows use get.ps1" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "unsupported architecture: $(uname -m)" ;;
esac

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

if [ "$VERSION" = "latest" ]; then
	VERSION=$(latest_release "$TMP/releases.json")
	[ -n "$VERSION" ] || die "could not find the latest release"
fi
[ "$(printf '%s' "$VERSION" | wc -l)" -eq 0 ] || die "version must look like v1.2.3"
printf '%s' "$VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$' || die "version must look like v1.2.3"

BASE=${VPSWATCH_BASE_URL:-https://github.com/$REPO/releases/download/$VERSION}
NAME="vpswatch-cli_${VERSION#v}_${OS}_$ARCH"

echo "Downloading vpswatch $VERSION ..."
fetch "$BASE/$NAME.tar.gz" "$TMP/$NAME.tar.gz"
fetch "$BASE/checksums.txt" "$TMP/checksums.txt"

if command -v ssh-keygen >/dev/null 2>&1; then
	fetch "$BASE/checksums.txt.sig" "$TMP/checksums.txt.sig"
	printf 'vpswatch-release %s\n' "$RELEASE_KEY" >"$TMP/signers"
	ssh-keygen -Y verify -f "$TMP/signers" -I vpswatch-release -n vpswatch-release -s "$TMP/checksums.txt.sig" <"$TMP/checksums.txt" >/dev/null 2>&1 ||
		[ "${VPSWATCH_ALLOW_UNSIGNED:-}" = "1" ] ||
		die "the release signature does not verify (needs OpenSSH 8.1+); nothing was installed. VPSWATCH_ALLOW_UNSIGNED=1 checks the sha256 only"
elif [ "${VPSWATCH_ALLOW_UNSIGNED:-}" != "1" ]; then
	die "ssh-keygen is needed to verify the release signature; nothing was installed. VPSWATCH_ALLOW_UNSIGNED=1 checks the sha256 only"
fi

WANT=$(grep " $NAME.tar.gz\$" "$TMP/checksums.txt" | cut -d' ' -f1)
[ -n "$WANT" ] || die "$NAME.tar.gz is not listed in checksums.txt"
[ "$(sha256 "$TMP/$NAME.tar.gz")" = "$WANT" ] || die "checksum mismatch; nothing was installed"

tar -xzf "$TMP/$NAME.tar.gz" -C "$TMP"
mkdir -p "$BIN_DIR"
install -m 0755 "$TMP/$NAME/vpswatch" "$BIN_DIR/vpswatch"
echo "Installed $BIN_DIR/vpswatch"

case ":$PATH:" in
*":$BIN_DIR:"*) ;;
*) echo "Add this line to your shell profile so 'vpswatch' works everywhere: export PATH=\"$BIN_DIR:\$PATH\"" ;;
esac

if [ "${VPSWATCH_NO_SETUP:-}" = "1" ]; then
	exit 0
fi
if [ -r /dev/tty ]; then
	exec "$BIN_DIR/vpswatch" setup </dev/tty
fi
echo "Now run: $BIN_DIR/vpswatch setup"
