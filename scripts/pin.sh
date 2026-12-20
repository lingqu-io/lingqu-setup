#!/bin/sh
# Writes the version and checksums of a release into the two install scripts.
#   scripts/pin.sh 1.0.0 dist/checksums.txt out/
set -eu
version=$1 sums=$2 out=$3
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$out"
set -- -e "s/@VERSION@/$version/"
for target in darwin_arm64 darwin_amd64 linux_arm64 linux_amd64 windows_amd64 windows_arm64; do
	file=lingqu_$target
	case $target in windows_*) file=$file.exe ;; esac
	sum=$(awk -v f="$file" '$2 == f || $2 == "*" f { print $1 }' "$sums")
	printf '%s' "$sum" | grep -Eq '^[0-9a-f]{64}$' || { echo "no checksum for $file" >&2; exit 1; }
	set -- "$@" -e "s/@$target@/$sum/"
done
for script in setup.sh setup.ps1; do
	sed "$@" "$here/$script" >"$out/$script"
	if grep -n '@[A-Za-z_0-9]*@' "$out/$script"; then echo "$script still has placeholders" >&2; exit 1; fi
done
