#!/usr/bin/env bash
# The cores: the built-in one and the lines a core release carries.
#
# The built-in core is the line go.mod pins (compat). Each other line is the
# same module with other replace lines, kept as an alternate module file in
# internal/cores/lines/<line>.mod (and .sum), which `go build -modfile` uses.
# lines/release.json is the core release the source stands at: its API, its
# serial and the mihomo of each line (internal/cores/release.go says what they
# mean). The tag core-API.SERIAL makes the release.
#
#   scripts/cores.sh tidy
#       writes the alternate module files again from go.mod; CI fails when
#       they differ from what is committed, so run it after every change of
#       go.mod (a dependency bump included). When the mihomo of a line
#       changed, it raises the serial of the core release.
#   scripts/cores.sh release
#       prints API.SERIAL.
#   scripts/cores.sh raise
#       raises the serial by hand and marks each line with it (-rSERIAL): a
#       change of the core that is not one of mihomo, to be released as a core.
#   scripts/cores.sh build GOOS GOARCH OUTDIR CHANNEL
#       builds every line, the built-in one too, for one system into
#       OUTDIR/Flint-core-API.SERIAL-LINE-MIHOMO-OS-ARCH.gz, with the flags
#       the core in the app is built with.
#   scripts/cores.sh vulncheck GOVULNCHECK GOOS/GOARCH...
#       runs govulncheck on each line's core for those systems, in a
#       scratch copy of the tree where the line's module files are go.mod
#       and go.sum: govulncheck takes no -modfile.
#   scripts/cores.sh check OUTDIR
#       unpacks the cores built for this machine and checks that each says
#       it is the line and the release it is named for.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
lines_dir="$root/internal/cores/lines"
release="$lines_dir/release.json"

# One line per core: its name, then the go mod edit flags that turn go.mod
# into it. A new fork release is a change of the version here.
lines=(
	"mainline -dropreplace=github.com/metacubex/mihomo -dropreplace=github.com/metacubex/utls"
	"full -replace=github.com/metacubex/mihomo=github.com/oviron/mihomo@v1.19.36-full.2"
)

# The same tags as CORE_TAGS in the Makefile.
core_tags=no_easytier,no_zerotier

tidy() {
	mkdir -p "$lines_dir"
	cd "$root"
	for entry in "${lines[@]}"; do
		read -r name edits <<<"$entry"
		mod="$lines_dir/$name.mod"
		cp go.mod "$mod"
		cp go.sum "$lines_dir/$name.sum"
		# shellcheck disable=SC2086 # the edits are separate flags
		go mod edit -modfile="$mod" $edits
		go mod tidy -modfile="$mod"
	done
	local was serial
	was=$(mihomos_said)
	serial=$(field serial)
	[ "$was" = "$(mihomos)" ] || serial=$((serial + 1))
	write_release "$(field api)" "$serial"
}

# field prints a number of release.json.
field() { sed -n "s/^  \"$1\": \([0-9]*\),*$/\1/p" "$release"; }

current() { echo "$(field api).$(field serial)"; }

# modfile prints the module file of a line.
modfile() {
	if [ "$1" = compat ]; then echo "$root/go.mod"; else echo "$lines_dir/$1.mod"; fi
}

# mihomo prints the version of mihomo a line links.
mihomo() {
	(cd "$root" && go list -m -modfile="$(modfile "$1")" -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' github.com/metacubex/mihomo)
}

# label prints the version of a line as release.json has it: the version of
# mihomo, with the revision "raise" gave it while mihomo is the same.
label() {
	local version said
	version=$(mihomo "$1")
	said=$(sed -n "s/^    \"$1\": \"\(.*\)\",*$/\1/p" "$release")
	case $said in "$version"-r*) echo "$said" ;; *) echo "$version" ;; esac
}

names_of_lines() {
	echo compat
	local entry
	for entry in "${lines[@]}"; do echo "${entry%% *}"; done
}

# mihomos prints the "mihomo" part of release.json as it should be, and
# mihomos_said as it is. With a serial, each line is marked with it.
mihomos() {
	local name out=
	for name in $(names_of_lines); do
		out="$out${out:+,
}    \"$name\": \"$(if [ -n "${1:-}" ]; then echo "$(mihomo "$name")-r$1"; else label "$name"; fi)\""
	done
	echo "$out"
}
mihomos_said() { sed -n 's/^    "/    "/p' "$release"; }

write_release() {
	local versions
	versions=$(mihomos "${3:-}")
	printf '{\n  "api": %s,\n  "serial": %s,\n  "mihomo": {\n%s\n  }\n}\n' "$1" "$2" "$versions" >"$release"
}

build() {
	[ $# -eq 4 ] || { echo "usage: $0 build GOOS GOARCH OUTDIR CHANNEL" >&2; exit 2; }
	local goos=$1 goarch=$2 out=$3 channel=$4 version os arch name ext=
	version=$(current)
	case $goos/$goarch in
	darwin/arm64 | windows/amd64 | windows/arm64 | linux/amd64 | linux/arm64) ;;
	*) echo "no cores for $goos/$goarch" >&2; exit 2 ;;
	esac
	read -r os arch <<<"$(names "$goos" "$goarch")"
	[ "$goos" = windows ] && ext=.exe
	mkdir -p "$out"
	out=$(cd "$out" && pwd)
	cd "$root"
	local ldflags="-s -w -X github.com/oviron/flint/internal/build.Version=core-$version -X github.com/oviron/flint/internal/build.Channel=$channel"
	# Linux and Windows cores are built without cgo, as the built-in ones are;
	# on macOS the toolchain's default, as make builds it.
	local cgo=0
	[ "$goos" = darwin ] && cgo=$(go env CGO_ENABLED)
	local work
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	for name in $(names_of_lines); do
		CGO_ENABLED=$cgo GOOS=$goos GOARCH=$goarch go build -modfile="$(modfile "$name")" -tags "$core_tags" \
			-trimpath -ldflags "$ldflags" -o "$work/flint-core$ext" ./cmd/flint-core
		gzip -9 -n -c "$work/flint-core$ext" >"$out/Flint-core-$version-$name-$(label "$name")-$os-$arch.gz"
		rm "$work/flint-core$ext"
	done
}

# names prints the system's name and architecture as the files say them.
names() {
	case $1 in darwin) printf macos ;; *) printf '%s' "$1" ;; esac
	case $2 in amd64) printf ' x64' ;; *) printf ' %s' "$2" ;; esac
}

check() {
	[ $# -eq 1 ] || { echo "usage: $0 check OUTDIR" >&2; exit 2; }
	local out=$1 version os arch name ext='' work said want
	version=$(current)
	read -r os arch <<<"$(names "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)")"
	[ "$os" = windows ] && ext=.exe
	work=$(mktemp -d)
	trap 'rm -rf "$work"' RETURN
	for name in $(names_of_lines); do
		gunzip -c "$out/Flint-core-$version-$name-$(label "$name")-$os-$arch.gz" >"$work/core$ext"
		chmod +x "$work/core$ext"
		said=$("$work/core$ext" -version)
		echo "$name: $said"
		want="{\"build\":\"core-$version\",\"api\":${version%.*},\"serial\":${version#*.},\"line\":\"$name\",\"mihomo\":\"$(label "$name")\"}"
		if [ "$said" != "$want" ]; then
			echo "the $name core is not $want" >&2
			exit 1
		fi
	done
}

vulncheck() {
	[ $# -ge 2 ] || { echo "usage: $0 vulncheck GOVULNCHECK GOOS/GOARCH..." >&2; exit 2; }
	local bin=$1 work system
	shift
	cd "$root"
	work=$(mktemp -d)
	trap 'git -C "$root" worktree remove --force "$work/tree" >/dev/null 2>&1; rm -rf "$work"' RETURN
	git worktree add --detach "$work/tree" >/dev/null
	for entry in "${lines[@]}"; do
		read -r name _ <<<"$entry"
		cp "$lines_dir/$name.mod" "$work/tree/go.mod"
		cp "$lines_dir/$name.sum" "$work/tree/go.sum"
		for system in "$@"; do
			echo "$name $system"
			(cd "$work/tree" && GOOS=${system%/*} GOARCH=${system#*/} "$bin" -tags "$core_tags" ./cmd/flint-core)
		done
	done
}

case ${1:-} in
tidy) tidy ;;
release) current ;;
raise) n=$(($(field serial) + 1)); write_release "$(field api)" "$n" "$n" ;;
vulncheck) shift; vulncheck "$@" ;;
build) shift; build "$@" ;;
check) shift; check "$@" ;;
*) echo "usage: $0 tidy | release | raise | build GOOS GOARCH OUTDIR CHANNEL | check OUTDIR | vulncheck GOVULNCHECK GOOS/GOARCH..." >&2; exit 2 ;;
esac
