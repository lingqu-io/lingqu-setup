#!/bin/sh
# Builds every release file and its checksums the way the release does. The
# result depends only on the source, the version and the Go release.
#   scripts/build.sh 1.0.0 dist
set -eu
version=$1 out=$2
cd "$(dirname "$0")/.."
mkdir -p "$out"
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/arm64 windows/amd64; do
	os=${target%/*} arch=${target#*/}
	file=lingqu_${os}_$arch
	[ "$os" = windows ] && file=$file.exe
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch GOAMD64=v1 GOARM64=v8.0 \
		go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$version" -o "$out/$file" .
done
cd "$out"
if command -v sha256sum >/dev/null 2>&1; then sha256sum lingqu_*; else shasum -a 256 lingqu_*; fi >checksums.txt
