package main

import (
	"strings"
	"testing"

	"github.com/flint-proxy/flint/internal/app"
)

func TestListSubscriptions(t *testing.T) {
	var out strings.Builder
	listSubscriptions(&out, []app.Subscription{
		{Name: "bare", Host: "a.example"},
		{Name: "work", Host: "b.example", Used: 1e9, Total: 5e9, Reset: 2000000000, Announce: "one\ntwo",
			Support: "https://t.example/help", Page: "https://b.example/TOKEN"},
		{Name: "same", Host: "c.example", Support: "https://D.example./TOKEN#support", Page: "https://d.example/TOKEN"},
		{Name: "self", Host: "c.example", Support: "https://c.example:443/TOKEN", Problem: "bad\x1b[2J"},
	})
	got := out.String()
	for _, want := range []string{"bare\ta.example\nwork\tb.example\n", "1.00 of 5.00 GB", "traffic resets: 2033-05-", "support: https://t.example/help", "    one\n    two\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("an escape sequence went through:\n%q", got)
	}
	if strings.Contains(got, "TOKEN") {
		t.Errorf("the page may carry a token:\n%s", got)
	}
}
