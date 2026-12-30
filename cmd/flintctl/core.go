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

	"github.com/oviron/flint/internal/app"
	"github.com/oviron/flint/internal/build"
	"github.com/oviron/flint/internal/cores"
	"github.com/oviron/flint/internal/helper"
	"github.com/oviron/flint/internal/store"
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
	if *f.dir == "" {
		return nil, nil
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

// cmdCore shows the core, updates it or goes back to the one the app carries;
// the app and the helper take it at the next start.
func cmdCore(args []string) error {
	m, err := coreManager(true)
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0 || len(args) == 1 && args[0] == "list":
		if m.Release {
			if err := m.Check(context.Background()); err != nil {
				fmt.Fprintln(os.Stderr, "newer cores were not looked for:", err)
			}
		}
		st := m.State()
		for _, line := range st.Lines {
			note := "built in"
			if line.Downloaded {
				note = "downloaded"
			}
			if line.Update != "" {
				note += ", " + line.Update + " is available"
			}
			if line.Error != "" {
				note += ": " + line.Error
			}
			fmt.Printf("mihomo %s  %s\n", line.Mihomo, note)
		}
		if !st.CanDownload {
			fmt.Println("this copy was built by hand: updates of the core come with releases")
		}
		return nil
	case len(args) == 1 && args[0] == "update":
		fetched, err := m.Update(context.Background(), cores.BuiltIn)
		if err != nil {
			return err
		}
		if !fetched {
			fmt.Println("the core is the newest")
			return nil
		}
		fmt.Println("the core is updated; it runs from the next start")
		printHelperInstall(m)
		return nil
	case len(args) == 1 && args[0] == "remove":
		return m.Remove(cores.BuiltIn)
	}
	return errors.New("usage: flintctl core [list] | update | remove")
}

// printHelperInstall says how the tunnel gets the core that runs next.
func printHelperInstall(m *cores.Manager) {
	run, quoted := "sudo flintctl", func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	if runtime.GOOS == "windows" {
		run, quoted = "as administrator: flintctl", func(s string) string { return `"` + s + `"` }
	}
	if dir, line := m.HelperCore(); dir != "" {
		fmt.Printf("for the tunnel, install the helper with it, %s helper install -core-dir %s -core-line %s\n", run, quoted(dir), line)
	} else {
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
