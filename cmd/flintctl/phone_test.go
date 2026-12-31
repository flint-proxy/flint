package main

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPhoneURI(t *testing.T) {
	got, err := phoneURI(phonePackage, "profiles/add", url.Values{"name": {"a b&c'd$(id)`\"+"}})
	if want := "'content://io.github.oviron.flint.adb/profiles/add?name=a%20b%26c%27d%24%28id%29%60%22%2B'"; err != nil || got != want {
		t.Errorf("%s %v", got, err)
	}
	for _, bad := range []string{"a'; id; '", "a b", "$(id)", "a?b"} {
		if got, err := phoneURI(phonePackage, bad, nil); err == nil {
			t.Errorf("%q went through: %s", bad, got)
		}
		if got, err := phoneURI(bad, "status", nil); err == nil {
			t.Errorf("package %q went through: %s", bad, got)
		}
	}
}

func TestPhoneAnswer(t *testing.T) {
	if got, err := phoneAnswer("a warning\n{\"ok\":true,\"result\":{\"a\":1}}\n"); err != nil || string(got) != `{"a":1}` {
		t.Errorf("%s %v", got, err)
	}
	if _, err := phoneAnswer(`{"ok":false,"error":{"code":"refused","message":"no"}}`); err == nil || err.Error() != "refused: no" {
		t.Error(err)
	}
	for _, bad := range []string{"", "\n", "oops"} {
		if _, err := phoneAnswer(bad); err == nil {
			t.Errorf("%q passed for an answer", bad)
		}
	}
}

func TestPickDevice(t *testing.T) {
	const head = "List of devices attached\n"
	if got, err := pickDevice(head + "A1 device product:x model:Pixel_8 transport_id:1\nB2 unauthorized usb:1\n\n"); err != nil || got != "A1" {
		t.Error(got, err)
	}
	for list, want := range map[string]string{
		head:                       "no phone",
		head + "B2 unauthorized\n": "B2 is unauthorized",
		head + "A1 device model:P\nB2 device model:TV\n": "A1 (P), B2 (TV)",
	} {
		if got, err := pickDevice(list); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %s %v", list, got, err)
		}
	}
}

// A stand-in for adb: it keeps what comes by stdin and answers a read.
func TestPhoneInputStaysOutOfTheArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/args"
case "$4" in
"content write"*) cat > "` + dir + `/in" ;;
*) echo '{"ok":true,"result":{"id":"1"}}' ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "adb"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ANDROID_SERIAL", "A1")
	file := filepath.Join(dir, "profile")
	if err := os.WriteFile(file, []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := cmdPhone([]string{"profiles/add", "name=x", "-input", file})
	if err != nil || string(result.(phoneResult)) != `{"id":"1"}` {
		t.Fatalf("%v %v", result, err)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	in, _ := os.ReadFile(filepath.Join(dir, "in"))
	if string(in) != "SECRET" || strings.Contains(string(args), "SECRET") || !strings.Contains(string(args), "-s A1 shell") {
		t.Errorf("in %q, args %q", in, args)
	}
}
