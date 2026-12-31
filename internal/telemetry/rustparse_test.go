package telemetry

import (
	"strings"
	"testing"
)

const sampleRust = `
thread 'main' panicked at crates/engine/src/engine.rs:42:9:
no route to Office.example:443, password=hunter2
stack backtrace:
   0: std::backtrace::Backtrace::force_capture
             at /rustc/abc/library/std/src/backtrace.rs:312:18
   1: core::panicking::panic_fmt
             at /rustc/abc/library/core/src/panicking.rs:80:14
   2: concord_engine::engine::Engine::setup::h0123456789abcdef
             at /home/tester/concord/crates/engine/src/engine.rs:42:9
   3: tokio::task::budget<core::task::Poll<()>, u8>
             at ./vendor/tokio/src/task/coop/mod.rs:133:5
   4: concord_flint::main
             at ./bins/flint/src/main.rs:60:5
`

func TestRustCrash(t *testing.T) {
	withIdentity(t, "/home/tester", "tester", false)
	records := crashRecords("core", sampleRust, false)
	if len(records) != 1 {
		t.Fatalf("%d crashes", len(records))
	}
	r := records[0]
	if r.Kind != "rust" || r.Type != "panic" || r.Process != "core" || r.Summary != "no route to <host>:443, password=<secret>" {
		t.Errorf("%+v", r)
	}
	if len(r.Frames) != 3 {
		t.Fatalf("frames %+v", r.Frames)
	}
	if poll := r.Frames[1]; poll.Module != "tokio::task" || *poll.InApp {
		t.Errorf("%+v", poll)
	}
	last := r.Frames[2]
	if last.Function != "concord_engine::engine::Engine::setup" || last.Module != "concord_engine::engine::Engine" ||
		last.File != "engine.rs" || last.Line != 42 || !*last.InApp || last.AbsPath != "~/concord/crates/engine/src/engine.rs" {
		t.Errorf("last %+v", last)
	}
	for _, secret := range []string{"Office", "hunter2", "/home/tester"} {
		if strings.Contains(r.Detail, secret) {
			t.Errorf("%s is in the report:\n%s", secret, r.Detail)
		}
	}
}

// A release build is stripped: the place of the panic is what is left.
func TestRustCrashWithoutNames(t *testing.T) {
	for _, text := range []string{
		"\nthread 'main' panicked at bins/flint/src/main.rs:7:1:\nboom\nstack backtrace:\n   0: <unknown>\n   1: <unknown>\n",
		"time=\"2026-12-31T00:00:00Z\" level=info msg=\"up\"\nthread 'main' (815) panicked at bins/flint/src/main.rs:7:1:\nboom\nnote: run with RUST_BACKTRACE=1 environment variable to display a backtrace\n",
	} {
		records := crashRecords("core", text, true)
		if len(records) != 1 || records[0].Summary != "boom" {
			t.Fatalf("%+v", records)
		}
		frames := records[0].Frames
		if len(frames) != 1 || frames[0].File != "main.rs" || frames[0].Line != 7 || frames[0].Function != "main.rs" {
			t.Errorf("%+v", frames)
		}
	}
}

func TestCrashesOfBothCores(t *testing.T) {
	records := crashRecords("core", samplePanic+sampleRust+samplePanic, false)
	var kinds []string
	for _, r := range records {
		kinds = append(kinds, r.Kind)
	}
	if strings.Join(kinds, " ") != "go rust go" {
		t.Fatalf("%v", kinds)
	}
	// A panic that ended one connection did not end the core.
	caught := strings.Replace(sampleRust, "'main'", "'tokio-rt-worker'", 1)
	if records := crashRecords("core", caught, false); len(records) != 0 {
		t.Fatalf("%+v", records)
	}
}
