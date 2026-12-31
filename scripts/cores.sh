#!/usr/bin/env bash
# The cores as a release of their own, which Flint downloads and updates them
# from.
#
# There are two lines: compat, the mihomo go.mod pins, and concord, the program
# bins/flint of the repository internal/cores/lines/concord.json names, at the
# revision it names. internal/cores/lines/release.json is the core release the
# source stands at: its API, its serial and the version of each line
# (internal/cores/release.go says what they mean). The tag core-API.SERIAL makes
# the release.
#
#   scripts/cores.sh tidy
#       writes release.json again from go.mod and concord.json, with the next
#       serial when a core changed; CI fails when it differs from what is
#       committed, so run it after a change of either.
#   scripts/cores.sh concord REVISION
#       pins Concord at a revision of its repository, given in full, and tidies.
#   scripts/cores.sh release
#       prints API.SERIAL.
#   scripts/cores.sh raise
#       raises the serial by hand and marks the mihomo core with it (-rSERIAL):
#       a change of that core that is not one of mihomo, to be released as a
#       core.
#   scripts/cores.sh build GOOS GOARCH OUTDIR CHANNEL
#       builds the mihomo core for one system into
#       OUTDIR/Flint-core-API.SERIAL-compat-VERSION-OS-ARCH.gz, with the flags
#       the core in the app is built with.
#   scripts/cores.sh build-concord GOOS GOARCH OUTDIR CHANNEL SOURCE
#       the same for Concord, from SOURCE, a checkout of the pinned revision.
#       It needs Rust and what Concord's own release needs for that system.
#   scripts/cores.sh beside SOURCE [PROFILE]
#       builds Concord from a checkout at any revision, for this machine and
#       with a cargo profile (release unless said), as ./flint-core-concord: a
#       copy of Flint built by hand runs it from beside its own core.
#   scripts/cores.sh check OUTDIR
#       unpacks each core built for this machine and checks that it says it is
#       the release it is named for.
#   scripts/cores.sh contract OUTDIR
#       unpacks Concord built for this machine and holds it to what Flint asks
#       of a core (cmd/flint-core/contract_test.go); not on Windows.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
lines="$root/internal/cores/lines"
release="$lines/release.json"
pin="$lines/concord.json"

# The same tags as CORE_TAGS in the Makefile.
core_tags=no_easytier,no_zerotier

tidy() {
	local serial
	serial=$(field serial)
	[ "$(said compat) $(said concord)" = "$(label compat) $(label concord)" ] || serial=$((serial + 1))
	write_release "$(field api)" "$serial" "$(label compat)" "$(label concord)"
}

# field prints a number of release.json, pinned a text of concord.json.
field() { sed -n "s/^  \"$1\": \([0-9]*\),*$/\1/p" "$release"; }
pinned() { sed -n "s/^  \"$1\": \"\(.*\)\",*$/\1/p" "$pin"; }

current() { echo "$(field api).$(field serial)"; }

# version prints the version of a line's core, said the one release.json has,
# and label the one it should have: with the revision "raise" gave it while the
# version is the same.
version() {
	case $1 in
	compat) (cd "$root" && go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' github.com/metacubex/mihomo) ;;
	concord) echo "v$(pinned version)-$(pinned revision | cut -c1-8)" ;;
	esac
}
said() { sed -n "s/^    \"$1\": \"\(.*\)\",*$/\1/p" "$release"; }
label() {
	local version
	version=$(version "$1")
	case $(said "$1") in "$version"-r*) said "$1" ;; *) echo "$version" ;; esac
}

write_release() {
	printf '{\n  "api": %s,\n  "serial": %s,\n  "mihomo": {\n    "compat": "%s",\n    "concord": "%s"\n  }\n}\n' "$1" "$2" "$3" "$4" >"$release.new"
	mv "$release.new" "$release"
}

raise() {
	local serial
	serial=$(($(field serial) + 1))
	write_release "$(field api)" "$serial" "$(version compat)-r$serial" "$(label concord)"
}

pin_concord() {
	[ $# -eq 1 ] && [[ $1 =~ ^[0-9a-f]{40}$ ]] || { echo "usage: $0 concord REVISION (40 hexadecimal digits)" >&2; exit 2; }
	local repository version
	repository=$(pinned repository)
	version=$(curl -fsSL "https://raw.githubusercontent.com/$repository/$1/Cargo.toml" | concord_version)
	[ -n "$version" ] || { echo "$repository has no version at $1" >&2; exit 1; }
	printf '{\n  "repository": "%s",\n  "revision": "%s",\n  "version": "%s"\n}\n' "$repository" "$1" "$version" >"$pin.new"
	mv "$pin.new" "$pin"
	tidy
}

# concord_version reads the version of the workspace from its Cargo.toml.
concord_version() { sed -n '/^\[workspace\.package\]/,/^\[/s/^version = "\(.*\)"$/\1/p'; }

known_system() {
	case $1 in
	darwin/arm64 | windows/amd64 | windows/arm64 | linux/amd64 | linux/arm64) ;;
	*) echo "no core for $1" >&2; exit 2 ;;
	esac
}

# file prints the name of a line's core for a system in the release.
file() {
	local os arch
	read -r os arch <<<"$(names "$2" "$3")"
	echo "Flint-core-$(current)-$1-$(label "$1")-$os-$arch.gz"
}

build() {
	[ $# -eq 4 ] || { echo "usage: $0 build GOOS GOARCH OUTDIR CHANNEL" >&2; exit 2; }
	local goos=$1 goarch=$2 out=$3 channel=$4 ext=
	known_system "$goos/$goarch"
	[ "$goos" = windows ] && ext=.exe
	mkdir -p "$out"
	out=$(cd "$out" && pwd)
	cd "$root"
	local ldflags
	ldflags="-s -w -X github.com/flint-proxy/flint/internal/build.Version=core-$(current) -X github.com/flint-proxy/flint/internal/build.Channel=$channel"
	# On Linux and Windows it is built without cgo, as the built-in one is;
	# on macOS the toolchain's default, as make builds it.
	local cgo=0
	[ "$goos" = darwin ] && cgo=$(go env CGO_ENABLED)
	local work
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	CGO_ENABLED=$cgo GOOS=$goos GOARCH=$goarch go build -tags "$core_tags" \
		-trimpath -ldflags "$ldflags" -o "$work/flint-core$ext" ./cmd/flint-core
	gzip -9 -n -c "$work/flint-core$ext" >"$out/$(file compat "$goos" "$goarch")"
}

build_concord() {
	[ $# -eq 5 ] || { echo "usage: $0 build-concord GOOS GOARCH OUTDIR CHANNEL SOURCE" >&2; exit 2; }
	local goos=$1 goarch=$2 out=$3 channel=$4 source=$5 ext='' target
	known_system "$goos/$goarch"
	[ "$goos" = windows ] && ext=.exe
	# Static on Linux, as the mihomo core is: it runs whatever libc is there.
	case $goos/$goarch in
	darwin/arm64) target=aarch64-apple-darwin ;;
	windows/amd64) target=x86_64-pc-windows-msvc ;;
	windows/arm64) target=aarch64-pc-windows-msvc ;;
	linux/amd64) target=x86_64-unknown-linux-musl ;;
	linux/arm64) target=aarch64-unknown-linux-musl ;;
	esac
	# The CA bundle is the one file Concord's own release puts in place.
	if [ "$(git -C "$source" rev-parse HEAD)" != "$(pinned revision)" ] ||
		[ -n "$(git -C "$source" status --porcelain --untracked-files=no -- . ':!assets/ca-certificates.crt')" ]; then
		echo "$source is not $(pinned repository) at $(pinned revision)" >&2
		exit 1
	fi
	if [ "$(concord_version <"$source/Cargo.toml")" != "$(pinned version)" ]; then
		echo "$source is not version $(pinned version)" >&2
		exit 1
	fi
	mkdir -p "$out"
	out=$(cd "$out" && pwd)
	local work
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	(
		cd "$source"
		concord_env "core-$(current)" "$channel"
		cargo run --locked -p xtask -- dist --target "$target" --host flint --out "$work"
	)
	gzip -9 -n -c "$work/concord-flint$ext" >"$out/$(file concord "$goos" "$goarch")"
}

# concord_env sets what the program says of itself with -version.
concord_env() {
	export FLINT_CORE_BUILD=$1 FLINT_CORE_CHANNEL=$2
	FLINT_CORE_SERIAL=$(field serial)
	FLINT_CORE_VERSION=${3:-$(label concord)}
	export FLINT_CORE_SERIAL FLINT_CORE_VERSION
}

beside() {
	[ $# -ge 1 ] || { echo "usage: $0 beside SOURCE [PROFILE]" >&2; exit 2; }
	local source=$1 profile=${2:-release} dir ext=''
	dir=$profile
	[ "$(go env GOHOSTOS)" != windows ] || ext=.exe
	[ "$profile" = dev ] && dir=debug
	(
		cd "$source"
		concord_env dev "${CHANNEL:-}" "v$(concord_version <Cargo.toml)-$(git rev-parse --short=8 HEAD)-local"
		cargo build --locked --profile "$profile" -p concord-flint
		cp "${CARGO_TARGET_DIR:-target}/$dir/concord-flint$ext" "$root/flint-core-concord$ext"
	)
}

# names prints the system's name and architecture as the files say them.
names() {
	case $1 in darwin) printf macos ;; *) printf '%s' "$1" ;; esac
	case $2 in amd64) printf ' x64' ;; *) printf ' %s' "$2" ;; esac
}

check() {
	[ $# -eq 1 ] || { echo "usage: $0 check OUTDIR" >&2; exit 2; }
	local out=$1 version goos goarch line packed ext='' work got want found=
	version=$(current)
	goos=$(go env GOHOSTOS) goarch=$(go env GOHOSTARCH)
	[ "$goos" = windows ] && ext=.exe
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	for line in compat concord; do
		packed="$out/$(file "$line" "$goos" "$goarch")"
		[ -f "$packed" ] || continue
		found=1
		gunzip -c "$packed" >"$work/$line$ext"
		chmod +x "$work/$line$ext"
		got=$("$work/$line$ext" -version)
		echo "$got"
		want="{\"build\":\"core-$version\",\"api\":${version%.*},\"serial\":${version#*.},\"line\":\"$line\",\"mihomo\":\"$(label "$line")\"}"
		if [ "$got" != "$want" ]; then
			echo "the core is not $want" >&2
			exit 1
		fi
	done
	[ -n "$found" ] || { echo "no core for this machine in $out" >&2; exit 1; }
}

contract() {
	[ $# -eq 1 ] || { echo "usage: $0 contract OUTDIR" >&2; exit 2; }
	local work packed
	packed="$1/$(file concord "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)")"
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	gunzip -c "$packed" >"$work/concord"
	chmod +x "$work/concord"
	(cd "$root" && FLINT_CONCORD_CORE="$work/concord" go test -count=1 ./cmd/flint-core)
}

command=${1:-}
[ $# -gt 0 ] && shift
case $command in
tidy) tidy ;;
concord) pin_concord "$@" ;;
release) current ;;
raise) raise ;;
build) build "$@" ;;
build-concord) build_concord "$@" ;;
beside) beside "$@" ;;
check) check "$@" ;;
contract) contract "$@" ;;
*) echo "usage: $0 tidy | concord REVISION | release | raise | build GOOS GOARCH OUTDIR CHANNEL | build-concord GOOS GOARCH OUTDIR CHANNEL SOURCE | beside SOURCE [PROFILE] | check OUTDIR | contract OUTDIR" >&2; exit 2 ;;
esac
