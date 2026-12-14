#!/bin/sh
set -eu

VERSION=${1:?usage: dist.sh vX.Y.Z}
V=${VERSION#v}
OUT=dist
LDFLAGS="-s -w -X main.version=$VERSION"
export CGO_ENABLED=0

[ -s internal/web/dist/index.html ] || { echo "dist.sh: build the UI first (make ui)" >&2; exit 1; }

rm -rf "$OUT"
mkdir -p "$OUT"

for arch in amd64 arm64; do
	name="vpswatch_${V}_linux_$arch"
	dir="$OUT/$name"
	mkdir -p "$dir"
	GOOS=linux GOARCH=$arch go build -trimpath -ldflags "$LDFLAGS" -o "$dir/" ./cmd/...
	cp -R deploy "$dir/deploy"
	for f in LICENSE README.md README.en.md; do [ -f "$f" ] && cp "$f" "$dir/"; done
	tar -C "$OUT" -czf "$OUT/$name.tar.gz" "$name"
	rm -rf "$dir"
done

for target in darwin/amd64 darwin/arm64 windows/amd64 windows/arm64 linux/amd64 linux/arm64; do
	os=${target%/*}
	arch=${target#*/}
	name="vpswatch-cli_${V}_${os}_$arch"
	dir="$OUT/$name"
	mkdir -p "$dir"
	GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDFLAGS" -o "$dir/" ./cmd/vpswatch
	[ -f LICENSE ] && cp LICENSE "$dir/"
	if [ "$os" = "windows" ]; then
		(cd "$OUT" && zip -qr "$name.zip" "$name")
	else
		tar -C "$OUT" -czf "$OUT/$name.tar.gz" "$name"
	fi
	rm -rf "$dir"
done

cp deploy/install.sh scripts/get.sh scripts/get.ps1 "$OUT/"
(cd "$OUT" && sha256sum ./*.tar.gz ./*.zip install.sh get.sh get.ps1 | sed 's| \./| |; s|  \./|  |' >checksums.txt)
ls -l "$OUT"
