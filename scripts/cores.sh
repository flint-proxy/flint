#!/usr/bin/env bash
# The core as a release of its own, which Flint updates its core from.
#
# The core is the mihomo go.mod pins. internal/cores/lines/release.json is the
# core release the source stands at: its API, its serial and its mihomo
# (internal/cores/release.go says what they mean). The tag core-API.SERIAL makes
# the release.
#
#   scripts/cores.sh tidy
#       writes release.json again from go.mod, with the next serial when the
#       mihomo changed; CI fails when it differs from what is committed, so
#       run it after a change of mihomo.
#   scripts/cores.sh release
#       prints API.SERIAL.
#   scripts/cores.sh raise
#       raises the serial by hand and marks the core with it (-rSERIAL): a
#       change of the core that is not one of mihomo, to be released as a core.
#   scripts/cores.sh build GOOS GOARCH OUTDIR CHANNEL
#       builds the core for one system into
#       OUTDIR/Flint-core-API.SERIAL-compat-MIHOMO-OS-ARCH.gz, with the flags
#       the core in the app is built with.
#   scripts/cores.sh check OUTDIR
#       unpacks the core built for this machine and checks that it says it is
#       the release it is named for.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
release="$root/internal/cores/lines/release.json"

# The name of the one line of cores (cores.Compat).
name=compat

# The same tags as CORE_TAGS in the Makefile.
core_tags=no_easytier,no_zerotier

tidy() {
	local serial
	serial=$(field serial)
	[ "$(said)" = "$(label)" ] || serial=$((serial + 1))
	write_release "$(field api)" "$serial" "$(label)"
}

# field prints a number of release.json.
field() { sed -n "s/^  \"$1\": \([0-9]*\),*$/\1/p" "$release"; }

current() { echo "$(field api).$(field serial)"; }

# mihomo prints the version of mihomo the core links, said the one release.json
# has, and label the one it should have: with the revision "raise" gave it
# while mihomo is the same.
mihomo() {
	(cd "$root" && go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' github.com/metacubex/mihomo)
}
said() { sed -n "s/^    \"$name\": \"\(.*\)\",*$/\1/p" "$release"; }
label() {
	local version
	version=$(mihomo)
	case $(said) in "$version"-r*) said ;; *) echo "$version" ;; esac
}

write_release() {
	printf '{\n  "api": %s,\n  "serial": %s,\n  "mihomo": {\n    "%s": "%s"\n  }\n}\n' "$1" "$2" "$name" "$3" >"$release.new"
	mv "$release.new" "$release"
}

build() {
	[ $# -eq 4 ] || { echo "usage: $0 build GOOS GOARCH OUTDIR CHANNEL" >&2; exit 2; }
	local goos=$1 goarch=$2 out=$3 channel=$4 version os arch ext=
	version=$(current)
	case $goos/$goarch in
	darwin/arm64 | windows/amd64 | windows/arm64 | linux/amd64 | linux/arm64) ;;
	*) echo "no core for $goos/$goarch" >&2; exit 2 ;;
	esac
	read -r os arch <<<"$(names "$goos" "$goarch")"
	[ "$goos" = windows ] && ext=.exe
	mkdir -p "$out"
	out=$(cd "$out" && pwd)
	cd "$root"
	local ldflags="-s -w -X github.com/oviron/flint/internal/build.Version=core-$version -X github.com/oviron/flint/internal/build.Channel=$channel"
	# On Linux and Windows it is built without cgo, as the built-in one is;
	# on macOS the toolchain's default, as make builds it.
	local cgo=0
	[ "$goos" = darwin ] && cgo=$(go env CGO_ENABLED)
	local work
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	CGO_ENABLED=$cgo GOOS=$goos GOARCH=$goarch go build -tags "$core_tags" \
		-trimpath -ldflags "$ldflags" -o "$work/flint-core$ext" ./cmd/flint-core
	gzip -9 -n -c "$work/flint-core$ext" >"$out/Flint-core-$version-$name-$(label)-$os-$arch.gz"
}

# names prints the system's name and architecture as the files say them.
names() {
	case $1 in darwin) printf macos ;; *) printf '%s' "$1" ;; esac
	case $2 in amd64) printf ' x64' ;; *) printf ' %s' "$2" ;; esac
}

check() {
	[ $# -eq 1 ] || { echo "usage: $0 check OUTDIR" >&2; exit 2; }
	local out=$1 version os arch ext='' work said want
	version=$(current)
	read -r os arch <<<"$(names "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)")"
	[ "$os" = windows ] && ext=.exe
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	gunzip -c "$out/Flint-core-$version-$name-$(label)-$os-$arch.gz" >"$work/core$ext"
	chmod +x "$work/core$ext"
	said=$("$work/core$ext" -version)
	echo "$said"
	want="{\"build\":\"core-$version\",\"api\":${version%.*},\"serial\":${version#*.},\"line\":\"$name\",\"mihomo\":\"$(label)\"}"
	if [ "$said" != "$want" ]; then
		echo "the core is not $want" >&2
		exit 1
	fi
}

case ${1:-} in
tidy) tidy ;;
release) current ;;
raise) n=$(($(field serial) + 1)); write_release "$(field api)" "$n" "$(mihomo)-r$n" ;;
build) shift; build "$@" ;;
check) shift; check "$@" ;;
*) echo "usage: $0 tidy | release | raise | build GOOS GOARCH OUTDIR CHANNEL | check OUTDIR" >&2; exit 2 ;;
esac
