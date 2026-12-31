package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// phonePackage is Flint on the phone; its canary and dev builds are
// packages of their own.
const phonePackage = "io.github.oviron.flint"

// phoneWait is more than the phone gives a command itself.
const phoneWait = 150 * time.Second

// phone is Flint on an Android phone that adb reaches. It answers commands
// at a content provider (adb/AdbProvider.kt of flint-android), which starts
// for a command and needs no screen; the list of them is its own, by "help".
type phone struct {
	device string // the serial; empty is $ANDROID_SERIAL or the only one there
	pkg    string
}

// cmdPhone passes a command on to the phone.
func cmdPhone(args []string) (any, error) {
	const usage = "usage: flintctl phone [-device ID] [-package NAME] COMMAND [NAME=VALUE...] [-input FILE] (- reads stdin); phone help lists the commands"
	p := phone{pkg: phonePackage}
	flags := flag.NewFlagSet("phone", flag.ContinueOnError)
	flags.StringVar(&p.device, "device", "", "the phone, as adb devices names it")
	flags.StringVar(&p.pkg, "package", phonePackage, "the package of Flint")
	from := flags.String("input", "", "the file a command takes, - for stdin")
	var words []string
	// Flags may stand on either side of the command.
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		if args = flags.Args(); len(args) > 0 {
			words, args = append(words, args[0]), args[1:]
		}
	}
	if len(words) == 0 {
		return nil, errors.New(usage)
	}
	params := map[string]string{}
	for _, word := range words[1:] {
		name, value, ok := strings.Cut(word, "=")
		if !ok {
			return nil, errors.New(usage)
		}
		params[name] = value
	}
	var input *string
	if *from != "" {
		text, err := readInput(*from)
		if err != nil {
			return nil, err
		}
		input = &text
	}
	result, err := p.run(words[0], params, input)
	if err != nil {
		return nil, err
	}
	return phoneResult(result), nil
}

// phoneResult is what the phone answered, as it did.
type phoneResult json.RawMessage

func (r phoneResult) MarshalJSON() ([]byte, error) { return r, nil }

func (r phoneResult) text(w, _ io.Writer) {
	var out bytes.Buffer
	if len(r) == 0 || string(r) == "null" || json.Indent(&out, r, "", "  ") != nil {
		return
	}
	fmt.Fprintln(w, out.String())
}

// run has the phone do a command. An input goes over apart from it, through
// stdin: it may hold keys, and arguments show in the list of processes.
func (p phone) run(command string, params map[string]string, input *string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), phoneWait)
	defer cancel()
	adb, err := adbPath()
	if err != nil {
		return nil, err
	}
	if p.device == "" {
		if p.device, err = onlyDevice(ctx, adb); err != nil {
			return nil, err
		}
	}
	query := url.Values{}
	for name, value := range params {
		query.Set(name, value)
	}
	if input != nil {
		name := make([]byte, 8)
		_, _ = rand.Read(name)
		query.Set("input", hex.EncodeToString(name))
		uri, err := phoneURI(p.pkg, "input/"+query.Get("input"), nil)
		if err != nil {
			return nil, err
		}
		if _, err := p.shell(ctx, adb, "content write --uri "+uri, *input); err != nil {
			return nil, err
		}
	}
	uri, err := phoneURI(p.pkg, command, query)
	if err != nil {
		return nil, err
	}
	out, err := p.shell(ctx, adb, "content read --uri "+uri, "")
	if err != nil {
		return nil, err
	}
	return phoneAnswer(out)
}

// phoneURI is the address of a command, quoted for the phone's shell.
func phoneURI(pkg, command string, query url.Values) (string, error) {
	for _, r := range pkg + command {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/-", r) {
			return "", fmt.Errorf("no such command or package: %s", command)
		}
	}
	uri := "content://" + pkg + ".adb/" + command
	if len(query) > 0 {
		// Encode leaves nothing the shell reads inside the quotes.
		uri += "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
	}
	return "'" + uri + "'", nil
}

// shell runs a command on the phone. The exit code of content says nothing
// of how it went: what it writes does.
func (p phone) shell(ctx context.Context, adb, command, stdin string) (string, error) {
	cmd := exec.CommandContext(ctx, adb, "-s", p.device, "shell", command)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	said := strings.TrimSpace(stderr.String())
	switch {
	case ctx.Err() != nil:
		return "", errors.New("the phone did not answer in time; what was asked may still be done")
	case strings.Contains(said+stdout.String(), "Could not find provider"):
		return "", fmt.Errorf("%s on the phone %s is missing or too old to be asked over adb: it takes 1.2.0", p.pkg, p.device)
	case said != "" && stdout.Len() == 0:
		line, _, _ := strings.Cut(said, "\n")
		if rest := strings.SplitN(said, "\n", 3); strings.HasPrefix(line, "Error while accessing provider") && len(rest) > 1 {
			line = rest[1]
		}
		return "", errors.New(line)
	case err != nil:
		return "", err
	}
	return stdout.String(), nil
}

// phoneAnswer reads the last line of what the phone wrote.
func phoneAnswer(out string) (json.RawMessage, error) {
	out = strings.TrimSpace(out)
	var answer struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  struct{ Code, Message string }
	}
	if err := json.Unmarshal([]byte(out[strings.LastIndexByte(out, '\n')+1:]), &answer); err != nil {
		return nil, errors.New("the phone gave no answer")
	}
	if !answer.OK {
		return nil, fmt.Errorf("%s: %s", answer.Error.Code, answer.Error.Message)
	}
	return answer.Result, nil
}

// adbPath finds adb: in PATH, or where the Android SDK is usually put.
func adbPath() (string, error) {
	if path, err := exec.LookPath("adb"); err == nil {
		return path, nil
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	home, _ := os.UserHomeDir()
	for _, sdk := range []string{
		os.Getenv("ANDROID_HOME"),
		os.Getenv("ANDROID_SDK_ROOT"),
		filepath.Join(home, "Library", "Android", "sdk"),
		filepath.Join(home, "Android", "Sdk"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"),
	} {
		path := filepath.Join(sdk, "platform-tools", name)
		if info, err := os.Stat(path); sdk != "" && err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("adb was not found: install the Android platform tools, or put adb in PATH")
}

// onlyDevice is the phone to ask when none is named: with several there it
// is not guessed.
func onlyDevice(ctx context.Context, adb string) (string, error) {
	if serial := os.Getenv("ANDROID_SERIAL"); serial != "" {
		return serial, nil
	}
	out, err := exec.CommandContext(ctx, adb, "devices", "-l").Output()
	if err != nil {
		return "", fmt.Errorf("adb devices: %w", err)
	}
	return pickDevice(string(out))
}

func pickDevice(list string) (string, error) {
	var ready, seen []string
	for _, line := range strings.Split(list, "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		for _, field := range fields[2:] {
			if model, ok := strings.CutPrefix(field, "model:"); ok {
				name += " (" + model + ")"
			}
		}
		if fields[1] != "device" {
			name += " is " + fields[1]
		} else {
			ready = append(ready, fields[0])
		}
		seen = append(seen, name)
	}
	switch {
	case len(ready) == 1:
		return ready[0], nil
	case len(seen) == 0:
		return "", errors.New("adb sees no phone: connect one with USB or wireless debugging on")
	case len(ready) == 0:
		return "", errors.New("adb sees no phone that is ready: " + strings.Join(seen, ", "))
	}
	return "", errors.New("adb sees several devices, name one: " + strings.Join(seen, ", "))
}
