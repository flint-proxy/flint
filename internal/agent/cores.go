package agent

import (
	"path/filepath"

	"github.com/flint-proxy/flint/internal/app"
	"github.com/flint-proxy/flint/internal/build"
	"github.com/flint-proxy/flint/internal/cores"
	"github.com/flint-proxy/flint/internal/helper"
	"github.com/flint-proxy/flint/internal/store"
)

// StartCores lets the person choose the core: the app runs the chosen one
// for the proxy modes and measurements, and the tunnel asks for the helper
// to be installed again with it. dir is the folder of the app's programs,
// where the built-in core is. Call it after helper.RunLocal and before the
// model starts, and after Updater is set.
func (a *Agent) StartCores(dir string) {
	data, err := store.Dir()
	if err != nil {
		return
	}
	m := &cores.Manager{
		Dir:         filepath.Join(data, "cores"),
		Version:     build.Version,
		Release:     build.Released(),
		BuiltInPath: filepath.Join(dir, app.CoreName),
		Proxy:       a.LocalProxy,
	}
	m.Changed = a.Changed
	m.Auto = func() bool { return a.Updater == nil || a.Updater.State().Auto }
	// The helper's core is compared with the chosen one in the status.
	m.Settled = func() {
		if a.Model != nil {
			a.Model.RefreshStatus()
		}
	}
	m.Running = func() string {
		st := a.Model.Snapshot().Status
		switch {
		case !st.Running:
			return ""
		case st.Core == nil || st.Core.Line == "":
			// Not known yet: any core may be the one that runs.
			return cores.Unknown
		}
		return st.Core.Line
	}
	a.Cores = m
	helper.PickLocalCore(m.Path)
	helper.ExpectedCore = m.Expected
	m.Start()
}

// coreArgs are the arguments of flintctl helper install that hand it the
// chosen core; none for the built-in one.
func (a *Agent) coreArgs() []string {
	if a.Cores == nil {
		return nil
	}
	switch dir, line := a.Cores.HelperCore(); {
	case dir != "":
		return []string{"-core-dir", dir, "-core-line", line}
	case line != "":
		return []string{"-core-line", line}
	}
	return nil
}

// CoreArgs are the arguments a host adds to flintctl helper install.
func (a *Agent) CoreArgs() []string { return a.coreArgs() }
