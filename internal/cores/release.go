package cores

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/oviron/flint/internal/say"
)

// tagPrefix starts the tag of a core release: core-1.4 is serial 4 of API 1.
const tagPrefix = "core-"

// ID names a core release.
//
// API is the contract between the app or the helper and a core: the frames
// of helper/protocol.go, the flags of cmd/flint-core, and what internal/core
// has to do for the configs internal/compile writes. Raise it in
// lines/release.json whenever a core built before the change would not serve
// an app built after it, or the other way round.
//
// Serial grows with every change of the cores, across APIs too;
// scripts/cores.sh tidy raises it when a line's mihomo changes.
type ID struct {
	API    int `json:"api"`
	Serial int `json:"serial"`
}

func (id ID) String() string { return strconv.Itoa(id.API) + "." + strconv.Itoa(id.Serial) }

func parseID(s string) (ID, bool) {
	api, serial, ok := strings.Cut(s, ".")
	if !ok {
		return ID{}, false
	}
	a, err1 := strconv.Atoi(api)
	n, err2 := strconv.Atoi(serial)
	id := ID{API: a, Serial: n}
	// Written the one way it is written: no sign, no leading zero.
	return id, err1 == nil && err2 == nil && a > 0 && n >= 0 && id.String() == s
}

// Release is lines/release.json: the core release the source stands at.
type Release struct {
	ID
	// Mihomo is the version of mihomo of each line. A core changed without
	// its mihomo carries the serial it changed at: v1.19.36-compat.2-r5.
	Mihomo map[string]string `json:"mihomo"`
}

// Own is the core release this program was built with.
func Own() Release {
	var r Release
	b, err := lineFiles.ReadFile("lines/release.json")
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err != nil {
		panic(err) // embedded, and read by the tests
	}
	return r
}

// label is the version of a line as release.json has it: mihomo is the
// version the module names.
func (r Release) label(line, mihomo string) string {
	if said := r.Mihomo[line]; strings.HasPrefix(said, mihomo+"-r") {
		return said
	}
	return mihomo
}

// takes says whether a build that stands at r can run cores of id: the same
// API, and none older than its own.
func (r Release) takes(id ID) bool { return id.API == r.API && id.Serial >= r.Serial }

// Takes says whether this build can run the core that says info of itself.
func Takes(info Info) bool { return info.Line != "" && Own().takes(info.ID()) }

// Asset is the file of a core release for a line and a system.
func Asset(id ID, line, mihomo, goos, goarch string) string {
	return "Flint-core-" + id.String() + "-" + line + "-" + mihomo + system(goos, goarch)
}

func system(goos, goarch string) string {
	os := map[string]string{"darwin": "macos", "windows": "windows", "linux": "linux"}[goos]
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[goarch]
	return "-" + os + "-" + arch + ".gz"
}

// coreFile is a file of a core release, read from its name.
type coreFile struct {
	id           ID
	name, mihomo string
}

// findFile finds the core of a line and a system in the sums of a core
// release. The name says the release and the mihomo, so both are signed.
func findFile(sums []byte, line, goos, goarch string) (coreFile, error) {
	for _, l := range strings.Split(string(sums), "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		name := strings.TrimPrefix(f[1], "*")
		rest, ok := strings.CutPrefix(name, "Flint-core-")
		if !ok {
			continue
		}
		if rest, ok = strings.CutSuffix(rest, system(goos, goarch)); !ok {
			continue
		}
		version, rest, _ := strings.Cut(rest, "-")
		mihomo, ok := strings.CutPrefix(rest, line+"-")
		if id, valid := parseID(version); ok && valid && mihomo != "" {
			return coreFile{id: id, name: name, mihomo: mihomo}, nil
		}
	}
	return coreFile{}, say.Errorf("the release has no %s core for this system", line)
}
