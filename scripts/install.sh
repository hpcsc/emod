#!/bin/sh
set -eu

repo="hpcsc/emod"
binary_name="emod"
checksums_name="checksums.txt"
api="${GITHUB_API_URL:-https://api.github.com}"
token="${GITHUB_TOKEN:-${GH_TOKEN:-}}"
install_dir="${INSTALL_DIR:-${HOME}/.local/bin}"

flag_channel=
dir_flag=

die() {
	printf 'install: %s\n' "$*" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Usage: install.sh [OPTIONS]

Installs emod from the GitHub releases of hpcsc/emod.

  --dir PATH       install directory, default ~/.local/bin
  --channel CH     release or prerelease; asked when omitted
  -h, --help       print this help

Needs curl, jq, tar, gzip, and sha256sum or shasum.
GITHUB_TOKEN or GH_TOKEN, when set, authorises the requests to GitHub.
EOF
}

parse_args() {
	while [ "$#" -gt 0 ]; do
		case "$1" in
		--dir)
			shift
			[ "$#" -gt 0 ] || die '--dir needs a value'
			install_dir=$1
			dir_flag=yes
			;;
		--channel)
			shift
			[ "$#" -gt 0 ] || die '--channel needs a value'
			flag_channel=$1
			;;
		-h | --help)
			usage
			exit 0
			;;
		*)
			die "unknown argument: $1"
			;;
		esac
		shift
	done
}

require_tools() {
	for tool in curl jq tar gzip; do
		command -v "$tool" >/dev/null 2>&1 || die "missing dependency: $tool"
	done

	if command -v sha256sum >/dev/null 2>&1; then
		checksummer=sha256sum
	elif command -v shasum >/dev/null 2>&1; then
		checksummer='shasum -a 256'
	else
		die 'missing dependency: sha256sum (or shasum)'
	fi
}

platform() {
	os=$(uname -s)
	case "$os" in
	Linux) goos=linux ;;
	Darwin) goos=darwin ;;
	*) die "unsupported operating system: $os" ;;
	esac

	machine=$(uname -m)
	case "$machine" in
	x86_64 | amd64) goarch=amd64 ;;
	aarch64 | arm64) goarch=arm64 ;;
	i386 | i686) goarch=i386 ;;
	*) die "unsupported architecture: $machine" ;;
	esac

	printf '%s-%s\n' "$goos" "$goarch"
}

github_get() {
	accept=$1
	url=$2
	curl -fsSL --retry 3 \
		-H "Accept: $accept" \
		-H 'X-GitHub-Api-Version: 2022-11-28' \
		-H 'User-Agent: emod-install' \
		${token:+-H "Authorization: Bearer $token"} \
		"$url"
}

choose_channel() {
	if [ -n "$flag_channel" ]; then
		case "$flag_channel" in
		release | prerelease)
			printf '%s\n' "$flag_channel"
			return
			;;
		*) die "unknown channel: $flag_channel (release or prerelease)" ;;
		esac
	fi

	printf 'Which release channel do you want to install from?\n' >&2
	printf '  1) release     the latest stable release\n' >&2
	printf '  2) prerelease  the latest build of main\n' >&2
	printf 'Choose [1]: ' >&2
	read -r choice || :
	case "${choice:-1}" in
	1) printf 'release\n' ;;
	2) printf 'prerelease\n' ;;
	*) die "invalid choice: $choice" ;;
	esac
}

versions_in_channel() {
	channel=$1
	releases_json=$2
	if [ "$channel" = prerelease ]; then
		want=true
	else
		want=false
	fi
	# the GitHub API lists releases newest first
	printf '%s\n' "$releases_json" |
		jq -r --argjson want "$want" '.[] | select((.draft | not) and .prerelease == $want) | .tag_name'
}

choose_version() {
	versions=$1
	version_count=$(printf '%s\n' "$versions" | sed -n '$=')

	printf '\nAvailable emod %s versions:\n' "$channel" >&2
	printf '%s\n' "$versions" | awk '{ printf "  %2d) %s\n", NR, $0 }' >&2

	if [ "$version_count" -eq 1 ]; then
		printf '%s\n' "$versions"
		return
	fi

	printf 'Which version? [1]: ' >&2
	read -r pick || :
	case "$pick" in
	'' | *[!0-9]*) pick=1 ;;
	esac
	if [ "$pick" -lt 1 ] || [ "$pick" -gt "$version_count" ]; then
		die "invalid version: $pick"
	fi
	printf '%s\n' "$versions" | sed -n "${pick}p"
}

choose_install_dir() {
	if [ -n "$dir_flag" ]; then
		printf '%s\n' "$install_dir"
		return
	fi

	printf 'Install emod to [%s]: ' "$install_dir" >&2
	read -r custom || :
	printf '%s\n' "${custom:-$install_dir}"
}

find_assets() {
	release_json=$(printf '%s\n' "$releases_json" | jq -c --arg tag "$tag" '.[] | select(.tag_name == $tag)')
	[ -n "$release_json" ] || die "could not find release $tag"

	archive_url=$(printf '%s\n' "$release_json" |
		jq -r --arg name "$archive_name" '.assets[] | select(.name == $name) | .url')
	checksums_url=$(printf '%s\n' "$release_json" |
		jq -r --arg name "$checksums_name" '.assets[] | select(.name == $name) | .url')
	[ -n "$archive_url" ] || die "release $tag has no $archive_name"
	[ -n "$checksums_url" ] || die "release $tag has no $checksums_name"
}

download_and_check() {
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT

	github_get application/octet-stream "$archive_url" >"$tmp/$archive_name" ||
		die "could not download $archive_name"
	github_get application/octet-stream "$checksums_url" >"$tmp/$checksums_name" ||
		die "could not download $checksums_name"

	expected=$(awk -v name="$archive_name" '$2 == name { print $1 }' "$tmp/$checksums_name")
	[ -n "$expected" ] || die "$checksums_name has no line for $archive_name"

	actual=$($checksummer "$tmp/$archive_name" | awk '{ print $1 }')
	[ "$expected" = "$actual" ] || die "checksum mismatch for $archive_name: got $actual, want $expected"
}

install_binary() {
	mkdir -p "$tmp/root"
	tar -xzf "$tmp/$archive_name" -C "$tmp/root"
	binary=$(find "$tmp/root" -type f -name "$binary_name" | head -n 1)
	[ -n "$binary" ] || die "$archive_name does not contain a $binary_name binary"

	mkdir -p "$install_dir"
	install -m 0755 "$binary" "$install_dir/$binary_name"
}

print_done() {
	printf '\nemod %s installed to %s/%s\n' "$tag" "$install_dir" "$binary_name"
	case ":$PATH:" in
	*":$install_dir:"*) ;;
	*)
		printf "Add %s to your PATH, for example:\n  export PATH=\"%s:\$PATH\"\n" "$install_dir" "$install_dir"
		;;
	esac
}

main() {
	parse_args "$@"
	require_tools

	archive_name="$binary_name-$(platform).tar.gz"
	channel=$(choose_channel)
	releases_json=$(github_get application/vnd.github+json "$api/repos/$repo/releases?per_page=100") ||
		die "could not fetch the releases of $repo"

	versions=$(versions_in_channel "$channel" "$releases_json")
	[ -n "$versions" ] || die "there is no $channel release of emod yet"

	tag=$(choose_version "$versions")
	install_dir=$(choose_install_dir)

	find_assets
	download_and_check
	install_binary
	print_done
}

main "$@"
