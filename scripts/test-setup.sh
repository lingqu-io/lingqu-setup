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
}
check "$work/zsh" /bin/zsh .zshrc
if [ "$(uname -s)" = Darwin ]; then check "$work/bash" /bin/bash .bash_profile; else check "$work/bash" /bin/bash .bashrc; fi
check "$work/fish" /usr/bin/fish .config/fish/conf.d/local-bin.fish
check "$work/other" /bin/sh .profile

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
