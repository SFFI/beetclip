package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseBackquoteAccelerators(t *testing.T) {
	for _, s := range []string{"Ctrl+`", "Ctrl+Backquote", "Ctrl+Backtick", "Ctrl+Oem3", "Ctrl+Shift+`"} {
		ks, err := ui.ParseKeyShortcut(s)
		t.Logf("%q => ks=%+v err=%v acc=%q", s, ks, err, ks.Accelerator())
	}
	// What does recording Ctrl+Backquote produce?
	ks := ui.KeyShortcut{Mods: ui.Ctrl, Key: ui.KeyBackquote}
	t.Logf("KeyBackquote acc=%q", ks.Accelerator())
	parsed, err := ui.ParseKeyShortcut(ks.Accelerator())
	t.Logf("roundtrip acc=%q parsed=%+v err=%v", ks.Accelerator(), parsed, err)
}
