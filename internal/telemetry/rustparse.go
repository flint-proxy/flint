package telemetry

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The Concord core writes the panic that ended it as Rust's own runtime does:
//
//	thread 'main' panicked at crates/engine/src/engine.rs:12:5:
//	the message, of one line or more
//	stack backtrace:
//	   0: concord_engine::engine::Engine::setup
//	             at crates/engine/src/engine.rs:12:5
//
// A panic of another thread ends one connection and not the core: it is no
// crash. A release build has no names in its stack, so the place in the first
// line is often all there is.
var (
	rustHeader = regexp.MustCompile(`^thread 'main' (?:\(\d+\) )?panicked at (.+?):(\d+):\d+:$`)
	rustFrame  = regexp.MustCompile(`^ *\d+: (?:0x[0-9a-f]+ - )?(.+)$`)
	rustPlace  = regexp.MustCompile(`^\s+at (.+?):(\d+)(?::\d+)?$`)
	rustHash   = regexp.MustCompile(`::h[0-9a-f]{16}$`)
)

const rustStack = "stack backtrace:"

type rustPart struct {
	rust bool
	text string
}

// splitRust takes the Rust panics out of a text, in order. A panic goes from
// its header to the next one, or to the header of a Go crash.
func splitRust(text string) []rustPart {
	var parts []rustPart
	var lines []string
	rust := false
	flush := func(next bool) {
		if len(lines) > 0 {
			parts = append(parts, rustPart{rust, strings.Join(lines, "\n")})
		}
		lines, rust = nil, next
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		switch {
		case rustHeader.MatchString(line):
			flush(true)
		case rust && goHeader.MatchString(line):
			flush(false)
		}
		lines = append(lines, line)
	}
	flush(false)
	return parts
}

// rustRecord reads one panic, which starts with its header.
func rustRecord(process, text string) Record {
	lines := strings.Split(strings.TrimRight(text, " \t\n"), "\n")
	rec := Record{Process: process, Kind: "rust", Type: "panic"}
	place := rustHeader.FindStringSubmatch(lines[0])
	lines[0] = ScrubPath(lines[0])
	stack := slices.Index(lines, rustStack)
	message := lines[1:]
	if stack > 0 {
		message = lines[1:stack]
	}
	for i, line := range message {
		// What came after the panic, when there is no stack to end it.
		if line == "" || strings.HasPrefix(line, "note: ") || strings.HasPrefix(line, `time="`) {
			if stack < 0 {
				lines = lines[:1+i]
			}
			message = message[:i]
			break
		}
		message[i] = ScrubLog(line)
	}
	if len(message) > 0 {
		rec.Summary = message[0]
	}
	if stack > 0 {
		for i := stack; i < len(lines); i++ {
			lines[i] = ScrubPath(lines[i])
		}
		rec.Frames = rustFrames(lines[stack+1:])
	}
	if len(rec.Frames) == 0 {
		// Named after its file, so that reports of one place are one issue.
		rec.Frames = []Frame{rustFrameAt(path.Base(place[1]), place[1], place[2])}
	}
	rec.Detail = strings.Join(lines, "\n")
	if len(rec.Detail) > maxDetail {
		rec.Detail = rec.Detail[:maxDetail]
	}
	return rec
}

// rustFrames reads the frames that say where they are, oldest call first and
// without the panic's own machinery at the top.
func rustFrames(lines []string) []Frame {
	var frames []Frame
	function := ""
	for _, line := range lines {
		if m := rustPlace.FindStringSubmatch(line); m != nil && function != "" {
			frames = append(frames, rustFrameAt(function, m[1], m[2]))
			function = ""
		} else if m := rustFrame.FindStringSubmatch(line); m != nil {
			function = rustHash.ReplaceAllLiteralString(m[1], "")
			if function == "core::panicking::panic_fmt" || function == "rust_begin_unwind" {
				frames, function = nil, ""
			}
		}
	}
	slices.Reverse(frames)
	return frames
}

func rustFrameAt(function, file, line string) Frame {
	n, _ := strconv.Atoi(line)
	file = ScrubPath(file)
	inApp := !strings.HasPrefix(file, "/rustc/") && !strings.HasPrefix(file, "/cargo/") && !strings.Contains(file, "/vendor/")
	// The types a function is made for hold paths of their own.
	module, _, _ := strings.Cut(function, "<")
	module = module[:max(strings.LastIndex(module, "::"), 0)]
	return Frame{Function: function, Module: module, File: path.Base(strings.ReplaceAll(file, `\`, "/")), AbsPath: file, Line: n, InApp: &inApp}
}
