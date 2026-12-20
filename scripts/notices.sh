#!/bin/sh
# Prints the licenses of everything linked into the program.
#   scripts/notices.sh > THIRD-PARTY-NOTICES.txt
set -eu
cd "$(dirname "$0")/.."
show() {
	printf '\n%s\n%s\n%s\n\n' "$line" "$1" "$line"
	tr -d '\r' <"$2"
}
line=$(printf '%078d' 0 | tr 0 -)
echo 'The lingqu program contains these components, each under its own license.'
# Packaged Go releases may lack the file; golang.org/x/sys carries the same text.
show 'Go standard library' "$(go list -m -f '{{.Dir}}' golang.org/x/sys)/LICENSE"
modules=$(for os in darwin linux windows; do
	GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' .
done | LC_ALL=C sort -u)
printf '%s\n' "$modules" | while read -r path version dir; do
	found=
	for file in "$dir"/LICENSE* "$dir"/COPYING* "$dir"/NOTICE*; do
		[ -f "$file" ] || continue
		show "$path $version" "$file"
		found=1
	done
	[ "$found" ] || { echo "no license file for $path" >&2; exit 1; }
done
