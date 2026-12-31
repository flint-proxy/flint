package cores

import (
	"runtime/debug"

	"github.com/flint-proxy/flint/internal/build"
)

// Info is what a core says of itself with -version.
type Info struct {
	// Build is the version of what it was built for: a version of Flint,
	// or core-API.SERIAL for a core release.
	Build string `json:"build"`
	// API and Serial are the core release its source stood at; see ID.
	API    int `json:"api"`
	Serial int `json:"serial"`
	// Line is the line of cores it belongs to.
	Line string `json:"line"`
	// Mihomo is the version of mihomo it links, as its module names it, with
	// the revision of the core when it has one (Release.Mihomo).
	Mihomo string `json:"mihomo"`
}

// ID is the core release the core belongs to.
func (i Info) ID() ID { return ID{API: i.API, Serial: i.Serial} }

const mihomoModule = "github.com/metacubex/mihomo"

// Self is the Info of the running program, read from what the linker
// recorded.
func Self() Info {
	own := Own()
	info := Info{Build: build.Version, API: own.API, Serial: own.Serial}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}
	for _, dep := range bi.Deps {
		if dep.Path != mihomoModule {
			continue
		}
		info.Line, info.Mihomo = Compat, dep.Version
		if dep.Replace != nil {
			info.Mihomo = dep.Replace.Version
		}
	}
	info.Mihomo = own.label(info.Line, info.Mihomo)
	return info
}
