#!/bin/sh
# Installs berth, Docker and Caddy on this server. Run it again to update.
#
#   curl -fsSL https://github.com/rft0/berth/releases/latest/download/install.sh | sudo sh
#
# When berth-linux-<arch> lies next to this script, that file is installed and
# nothing is downloaded from GitHub.
#
#   BERTH_VERSION=v1.2.3   install this release instead of the latest
#   BERTH_BASE_URL=...     download from somewhere else

set -eu

REPO=rft0/berth
TARGET=/usr/local/bin/berth

fail() {
	echo "Error: $*" >&2
	exit 1
}

download() { # url file
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		fail "curl or wget is needed"
	fi || fail "could not download $1"
}

# Everything runs from main, called on the last line, so that a download of
# this script that breaks off halfway does nothing at all.
main() {
	[ "$(uname -s)" = Linux ] || fail "this script is for the Linux server. On your PC, use berth setup user@host"
	[ "$(id -u)" = 0 ] || fail "run this as root, for example with sudo"
	case "$(uname -m)" in
	x86_64) file=berth-linux-amd64 ;;
	aarch64 | arm64) file=berth-linux-arm64 ;;
	*) fail "berth does not support $(uname -m)" ;;
	esac

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT

	# With `curl | sh` there is no script file and $0 is just "sh".
	here=
	case "$0" in
	*install.sh) here=$(cd "$(dirname "$0")" && pwd) ;;
	esac
	if [ -n "$here" ] && [ -f "$here/$file" ]; then
		echo "→ Installing $here/$file"
		cp "$here/$file" "$tmp/$file"
	else
		if [ -n "${BERTH_BASE_URL:-}" ]; then
			base=$BERTH_BASE_URL
		elif [ -n "${BERTH_VERSION:-}" ]; then
			base=https://github.com/$REPO/releases/download/$BERTH_VERSION
		else
			base=https://github.com/$REPO/releases/latest/download
		fi
		echo "→ Downloading berth"
		download "$base/$file" "$tmp/$file"
		download "$base/checksums.txt" "$tmp/checksums.txt"
		want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/checksums.txt")
		got=$(sha256sum "$tmp/$file" | cut -d ' ' -f 1)
		[ -n "$want" ] || fail "checksums.txt does not list $file"
		[ "$want" = "$got" ] || fail "the download is damaged: its checksum does not match"
	fi

	# Move it into place in one step: berth may be running right now.
	install -o root -g root -m 755 "$tmp/$file" "$TARGET.new"
	mv "$TARGET.new" "$TARGET"

	# With `curl | sh` the input is this script, so setup asks its questions on
	# the terminal. Without one, such as in cloud-init, it asks nothing.
	if (: </dev/tty) 2>/dev/null; then
		"$TARGET" setup </dev/tty
	else
		"$TARGET" setup </dev/null
	fi

	echo
	echo "Next, if you have not done it yet, turn on the dashboard here:"
	echo "  sudo berth dashboard on berth.example.com"
	echo "Then, on your PC, with berth from https://github.com/$REPO/releases/latest:"
	echo "  berth login berth.example.com"
	echo "  berth deploy my-app --domain my-app.example.com"
}

main
