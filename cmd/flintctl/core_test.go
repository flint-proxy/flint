package main

import (
	"testing"

	"github.com/oviron/flint/internal/helper"
)

func TestAHeldTunnelIsNotDroppedForAnotherCore(t *testing.T) {
	for name, c := range map[string]struct {
		status helper.Status
		held   bool
	}{
		"off":           {helper.Status{}, false},
		"proxy":         {helper.Status{Running: true, Mode: helper.ModeProxy}, false},
		"tunnel":        {helper.Status{Running: true, Mode: helper.ModeTUN}, true},
		"guard holding": {helper.Status{Blocked: true}, true},
	} {
		if got := tunnelHeld(c.status); got != c.held {
			t.Errorf("%s: held is %v, want %v", name, got, c.held)
		}
	}
}
