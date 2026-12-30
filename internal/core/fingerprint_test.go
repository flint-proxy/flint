package core

import (
	"testing"
)

func TestAdaptFingerprint(t *testing.T) {
	for name, want := range map[string]string{
		"chrome":    "chrome",    // known everywhere
		"chrome999": "chrome",    // no such fingerprint: the one it was made from
		"nonsense1": "nonsense1", // no counterpart: left for the core to refuse
		"none":      "none",
		"":          "",
	} {
		proxy := map[string]any{"name": "a", "client-fingerprint": name}
		adaptFingerprint(proxy)
		if got, _ := proxy["client-fingerprint"].(string); got != want {
			t.Errorf("adaptFingerprint(%q) = %q, want %q", name, got, want)
		}
	}
	// The import writes chrome155, so the core has to know it.
	const want = "chrome155"
	proxy := map[string]any{"client-fingerprint": "chrome155"}
	adaptFingerprint(proxy)
	if proxy["client-fingerprint"] != want {
		t.Errorf("the core runs chrome155 as %v, want %s", proxy["client-fingerprint"], want)
	}
	download := map[string]any{"client-fingerprint": "chrome155"}
	adaptFingerprint(map[string]any{"xhttp-opts": map[string]any{"download-settings": download}})
	if download["client-fingerprint"] != want {
		t.Errorf("the download half runs chrome155 as %v, want %s", download["client-fingerprint"], want)
	}
}
