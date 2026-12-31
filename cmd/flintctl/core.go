package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/flint-proxy/flint/internal/app"
	"github.com/flint-proxy/flint/internal/build"
	"github.com/flint-proxy/flint/internal/cores"
	"github.com/flint-proxy/flint/internal/helper"
	"github.com/flint-proxy/flint/internal/store"
)

// chosenCoreFlags are the flags of helper install that hand it the core the
// person chose in place of the built-in one.
type chosenCoreFlags struct{ dir, line *string }

func addChosenCoreFlags(flags *flag.FlagSet) chosenCoreFlags {
	return chosenCoreFlags{
		dir:  flags.String("core-dir", "", "the folder of a downloaded core to run in place of the built-in one"),
		line: flags.String("core-line", "", "the line of that core: "+strings.Join(cores.Lines(), ", ")),
	}
}

// check reads and checks the chosen core before anything is stopped: the
// signature of the release, that it is a core for this build and system,
// and its hash. What is checked is what placeChosenCore writes; nil is the
// built-in core.
func (f chosenCoreFlags) check() ([]byte, error) {
	if *f.dir == "" && *f.line == "" {
		return nil, nil
	}
	if *f.dir == "" {
		// A line with no folder is one a copy built by hand carries beside
		// flintctl: it is trusted as the built-in core there is, and no
		// further. A release has none.
		self, err := os.Executable()
		if err != nil {
			return nil, err
		}
		path := cores.Beside(self, *f.line)
		if path == "" {
			return nil, fmt.Errorf("no core %q beside flintctl", *f.line)
		}
		return os.ReadFile(path)
	}
	program, err := cores.VerifyDir(*f.dir, *f.line)
	if err != nil {
		return nil, fmt.Errorf("the chosen core did not check: %w", err)
	}
	return program, nil
}

// placeChosenCore writes the checked core where the helper takes it at
// start, or removes the one there when program is nil, so that the helper
// runs the built-in core. Call it with the helper stopped.
func placeChosenCore(program []byte) error {
	path := helper.ChosenCorePath()
	if program == nil {
		return retry(func() error {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		})
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, program, 0o700); err != nil {
		return err
	}
	return retry(func() error { return os.Rename(tmp, path) })
}

// retry tries for a while: on Windows a program cannot be replaced or
// removed while it runs, and the core of the helper just stopped may take a
// moment to end.
func retry(f func() error) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := f()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// coreNames are the lines by the names people know them by; the names of the
// lines themselves are taken too.
var coreNames = map[string]string{cores.Compat: "mihomo", cores.Concord: "concord"}

func lineNamed(name string) string {
	for line, known := range coreNames {
		if strings.EqualFold(name, known) {
			return line
		}
	}
	return name
}

// cmdCore lists the cores, chooses one, updates one or removes a download;
// the app and the helper take the choice at the next start.
func cmdCore(args []string) error {
	m, err := coreManager(true)
	if err != nil {
		return err
	}
	// Without a name it is the chosen core that is updated.
	line := m.Selected()
	if len(args) == 2 {
		line = lineNamed(args[1])
	}
	switch {
	case len(args) == 0 || len(args) == 1 && args[0] == "list":
		listCores(m)
		return nil
	case len(args) == 2 && args[0] == "use":
		if err := m.Select(context.Background(), line); err != nil {
			return err
		}
		if m.Selected() != line {
			return errors.New("another core was chosen meanwhile")
		}
		fmt.Printf("%s runs from the next start\n", coreNames[line])
		printHelperInstall(m)
		return nil
	case len(args) <= 2 && args[0] == "update":
		fetched, err := m.Update(context.Background(), line)
		if err != nil {
			return err
		}
		if !fetched {
			fmt.Printf("%s is the newest\n", coreNames[line])
			return nil
		}
		if line != m.Selected() {
			fmt.Printf("%s is downloaded\n", coreNames[line])
			return nil
		}
		fmt.Printf("%s is updated; it runs from the next start\n", coreNames[line])
		printHelperInstall(m)
		return nil
	case len(args) == 1 && args[0] == "remove":
		return m.Remove(cores.BuiltIn)
	case len(args) == 2 && args[0] == "remove":
		return m.Remove(line)
	}
	return errors.New("usage: flintctl core [list] | use mihomo|concord | update [CORE] | remove [CORE]")
}

// coreState is what the list says, for programs.
func coreState() (any, error) {
	m, err := coreManager(true)
	if err != nil {
		return nil, err
	}
	if m.Release {
		// Without the network the state is what is known.
		_ = m.Check(context.Background())
	}
	return m.State(), nil
}

// listCores prints a line for each core, the chosen one marked.
func listCores(m *cores.Manager) {
	if m.Release {
		if err := m.Check(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "newer cores were not looked for:", err)
		}
	}
	st := m.State()
	for _, line := range st.Lines {
		mark := " "
		if line.ID == st.Selected {
			mark = "*"
		}
		var note string
		switch {
		case line.Downloaded:
			note = "downloaded"
		case line.BuiltIn:
			note = "built in"
		case line.State == "ready":
			note = "beside this copy"
		default:
			note = "not downloaded"
		}
		if line.ID == st.Selected && line.ID != st.Active {
			note += ", chosen: " + coreNames[st.Active] + " runs until it is downloaded"
		}
		if line.Update != "" {
			note += ", " + line.Update + " is available"
		}
		if line.Error != "" {
			note += ": " + line.Error
		}
		fmt.Printf("%s %-8s %-22s %s\n", mark, coreNames[line.ID], line.Mihomo, note)
	}
	if !st.CanDownload {
		fmt.Println("this copy was built by hand: other cores and updates come with releases")
	}
}

// tunnelHeld says that the tunnel is on, or that its guard still holds the
// host closed: putting the helper in again would end both.
func tunnelHeld(st helper.Status) bool {
	return st.Blocked || st.Running && st.Mode == helper.ModeTUN
}

// printHelperInstall says how the tunnel gets the core that runs next.
func printHelperInstall(m *cores.Manager) {
	if st, err := app.Status(); err == nil && tunnelHeld(st) {
		fmt.Println("the tunnel is on, and installing the helper would end it: turn it off first")
	}
	run, quoted := "sudo flintctl", func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	if runtime.GOOS == "windows" {
		run, quoted = "as administrator: flintctl", func(s string) string { return `"` + s + `"` }
	}
	switch dir, line := m.HelperCore(); {
	case dir != "":
		fmt.Printf("for the tunnel, install the helper with it, %s helper install -core-dir %s -core-line %s\n", run, quoted(dir), line)
	case line != "":
		fmt.Printf("for the tunnel, install the helper with it, %s helper install -core-line %s\n", run, line)
	default:
		fmt.Printf("for the tunnel, install the helper again, %s helper install\n", run)
	}
}

// coreManager is the choice of core as the app keeps it; asked, it learns
// the built-in core's version, which takes running it.
func coreManager(ask bool) (*cores.Manager, error) {
	dir, err := store.Dir()
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	m := &cores.Manager{
		Dir:         filepath.Join(dir, "cores"),
		Version:     build.Version,
		Release:     build.Released(),
		BuiltInPath: filepath.Join(filepath.Dir(self), app.CoreName),
	}
	// The app may run one of the downloaded cores; the helper has a copy of
	// its own.
	m.Running = func() string {
		if helper.LocalRunning(filepath.Join(dir, "core")) {
			return cores.Unknown
		}
		return ""
	}
	if ask {
		m.ReadBuiltIn()
	}
	return m, nil
}
