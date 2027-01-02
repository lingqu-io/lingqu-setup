#!/bin/sh
# Installs the Lingqu setup wizard (Claude Code, Codex, Antigravity CLI) on macOS or Linux and starts it.
# Verifies SHA-256 against pinned release checksums before installing.
#   curl -fsSL https://lingqu.io/setup.sh | sh
set -eu

# Filled in by scripts/pin.sh for each release. The download must match these
# checksums, so a damaged or swapped file is never installed.
version='@VERSION@'
checksum() {
	case $1 in
	darwin_arm64) echo '@darwin_arm64@' ;;
	darwin_amd64) echo '@darwin_amd64@' ;;
	linux_arm64) echo '@linux_arm64@' ;;
	linux_amd64) echo '@linux_amd64@' ;;
	esac
}

base=https://github.com/lingqu-io/lingqu-setup/releases/download

main() {
	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "this system is not supported; on Windows run: irm https://lingqu.io/setup.ps1 | iex" ;;
	esac
	case "$(uname -m)" in
	arm64 | aarch64) arch=arm64 ;;
	x86_64 | amd64) arch=amd64 ;;
	*) fail "this processor is not supported: $(uname -m)" ;;
	esac
	# A terminal under Rosetta reports an Intel processor.
	if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
		arch=arm64
	fi

	dir=$HOME/.local/bin
	mkdir -p "$dir"
	tmp=$(mktemp "$dir/.lingqu.XXXXXX")
	trap 'rm -f "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM

	url=$base/v$version/lingqu_${os}_${arch}
	failed="download failed; check that you can reach github.com: $url"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --proto '=https' --tlsv1.2 --retry 2 -o "$tmp" "$url" || fail "$failed"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$tmp" "$url" || fail "$failed"
	else
		fail "curl or wget is needed"
	fi
	# With --retry, some curl releases report success for a missing file.
	[ -s "$tmp" ] || fail "$failed"
	if command -v sha256sum >/dev/null 2>&1; then
		got=$(sha256sum "$tmp")
	else
		got=$(shasum -a 256 "$tmp")
	fi
	[ "${got%% *}" = "$(checksum "${os}_$arch")" ] || fail "the download does not match its checksum; nothing was installed"
	chmod 755 "$tmp"
	mv -f "$tmp" "$dir/lingqu"
	add_to_path

	# The script itself may be coming in through standard input.
	if [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
		"$dir/lingqu" "$@" </dev/tty
	else
		echo "Installed lingqu (SHA-256 verified). Open a terminal and run: lingqu"
	fi
}

# The clients' own installers use ~/.local/bin too, so one line serves them all.
add_to_path() {
	case ":$PATH:" in *":$dir:"*) return ;; esac
	# shellcheck disable=SC2016 # the startup file expands $HOME, not this script
	line='export PATH="$HOME/.local/bin:$PATH"'
	user_shell=${SHELL:-}
	case "${user_shell##*/}" in
	zsh) rc=${ZDOTDIR:-$HOME}/.zshrc ;;
	bash)
		rc=$HOME/.bashrc
		if [ "$os" = darwin ]; then
			# Login shells read only the first of these that exists.
			rc=$HOME/.bash_profile
			for file in .bash_profile .bash_login .profile; do
				if [ -f "$HOME/$file" ]; then rc=$HOME/$file && break; fi
			done
		fi
		;;
	fish)
		rc=${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/local-bin.fish
		# shellcheck disable=SC2016
		line='fish_add_path -g "$HOME/.local/bin"'
		mkdir -p "${rc%/*}"
		;;
	*) rc=$HOME/.profile ;;
	esac
	if [ -f "$rc" ] && grep -v '^[[:space:]]*#' "$rc" | grep -qF '.local/bin'; then return; fi
	printf '\n%s\n' "$line" >>"$rc"
	echo "Added ~/.local/bin to PATH in $rc"
}

fail() {
	echo "lingqu-setup: $1" >&2
	exit 1
}

# Nothing runs until the whole script has arrived.
main "$@"
