#!/bin/sh
# Runs setup.sh against files built here instead of a published release.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
scripts/build.sh 0.0.1 "$work/v0.0.1"
scripts/pin.sh 0.0.1 "$work/v0.0.1/checksums.txt" "$work/pinned"
sed -e "s|^base=.*|base=file://$work|" -e "s/ --proto '=https' --tlsv1.2//" "$work/pinned/setup.sh" >"$work/setup.sh"

check() { # home, shell, startup file
	mkdir -p "$1"
	for _ in first again; do
		# As the published command does: the script arrives through a pipe.
		env -i HOME="$1" SHELL="$2" PATH=/usr/bin:/bin:/usr/sbin:/sbin sh <"$work/setup.sh" >"$work/out" 2>&1
	done
	[ "$(env -i HOME="$1" "$1/.local/bin/lingqu" version)" = "lingqu 0.0.1" ]
	[ "$(grep -c '\.local/bin' "$1/$3")" = 1 ]
	[ "$(ls -A "$1/.local/bin")" = lingqu ]
	echo 1 | env -i HOME="$1" PATH=/usr/bin:/bin:/usr/sbin:/sbin "$1/.local/bin/lingqu" --plain uninstall >"$work/out" 2>&1
	[ -z "$(ls -A "$1/.local/bin")" ]
}
check "$work/zsh" /bin/zsh .zshrc
if [ "$(uname -s)" = Darwin ]; then check "$work/bash" /bin/bash .bash_profile; else check "$work/bash" /bin/bash .bashrc; fi
check "$work/fish" /usr/bin/fish .config/fish/conf.d/local-bin.fish
check "$work/other" /bin/sh .profile

# An older program updates itself with the script the website serves.
home=$work/update
mkdir -p "$home/.local/bin" "$work/site"
cp "$work/setup.sh" "$work/site/setup.sh"
CGO_ENABLED=0 go build -tags fakegateway -ldflags '-X main.version=0.0.0' -o "$home/.local/bin/lingqu" .
python3 -m http.server 18990 --bind 127.0.0.1 --directory "$work/site" >"$work/server" 2>&1 &
server=$!
trap '{ kill "$server"; wait "$server"; } 2>/dev/null || true; rm -r "$work"' EXIT
for _ in 1 2 3 4 5 6 7 8 9 10; do
	if curl -fs -o /dev/null http://127.0.0.1:18990/setup.sh; then break; fi
	sleep 0.3
done
env -i HOME="$home" SHELL=/bin/zsh PATH=/usr/bin:/bin:/usr/sbin:/sbin "$home/.local/bin/lingqu" update >"$work/out" 2>&1 || { cat "$work/out" >&2; exit 1; }
[ "$(env -i HOME="$home" "$home/.local/bin/lingqu" version)" = "lingqu 0.0.1" ]
[ "$(ls -A "$home")" = .local ] && [ "$(ls -A "$home/.local/bin")" = lingqu ]

# Agreeing to the update in the wizard installs it and opens the new version.
CGO_ENABLED=0 go build -tags fakegateway -ldflags '-X main.version=0.0.0' -o "$home/.local/bin/lingqu" .
cat >"$work/site/setup.sh" <<'EOF'
version='0.0.1'
rm "$HOME/.local/bin/lingqu"
printf '#!/bin/sh\necho "opened again: $*"\n' >"$HOME/.local/bin/lingqu"
chmod 755 "$HOME/.local/bin/lingqu"
EOF
printf '1\n1\n' | env -i HOME="$home" PATH=/usr/bin:/bin:/usr/sbin:/sbin "$home/.local/bin/lingqu" --plain >"$work/out" 2>&1 || { cat "$work/out" >&2; exit 1; }
[ "$(tail -n 1 "$work/out")" = 'opened again: --plain' ]

# A mention in a comment is not a PATH entry.
mkdir "$work/comment"
echo '# ~/.local/bin is not on PATH yet' >"$work/comment/.zshrc"
env -i HOME="$work/comment" SHELL=/bin/zsh PATH=/usr/bin:/bin:/usr/sbin:/sbin sh "$work/setup.sh" >"$work/out" 2>&1
grep -q '^export PATH=.*\.local/bin' "$work/comment/.zshrc"

# Containers and ssh commands often have no SHELL, and /bin/sh is often dash.
if [ -x /bin/dash ]; then
	mkdir "$work/dash"
	env -i HOME="$work/dash" PATH=/usr/bin:/bin:/usr/sbin:/sbin /bin/dash "$work/setup.sh" >"$work/out" 2>&1
	grep -q '\.local/bin' "$work/dash/.profile"
fi

# A failed download is reported as one, even by a curl that claims success.
mkdir "$work/bin" "$work/offline"
printf '#!/bin/sh\n' >"$work/bin/curl"
chmod +x "$work/bin/curl"
if env -i HOME="$work/offline" PATH="$work/bin:/usr/bin:/bin:/usr/sbin:/sbin" sh "$work/setup.sh" >"$work/out" 2>&1; then
	echo "installed an empty file" >&2
	exit 1
fi
grep -q 'download failed' "$work/out"
[ -z "$(ls -A "$work/offline/.local/bin")" ]

# A file that does not match its checksum is refused and leaves nothing behind.
for file in "$work"/v0.0.1/lingqu_*; do echo changed >>"$file"; done
mkdir "$work/bad"
if env -i HOME="$work/bad" SHELL=/bin/zsh PATH=/usr/bin:/bin:/usr/sbin:/sbin sh "$work/setup.sh" >"$work/out" 2>&1; then
	echo "installed a changed file" >&2
	exit 1
fi
grep -q 'does not match its checksum' "$work/out"
[ -z "$(ls -A "$work/bad/.local/bin")" ] && [ ! -e "$work/bad/.zshrc" ]
echo "setup.sh: ok"
