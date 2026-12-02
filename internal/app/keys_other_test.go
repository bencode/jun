//go:build !darwin

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// editMod selects all in a text field with A: Control.
const editMod = ui.Ctrl

// TestPlatformModsKeepShortcutsApart maps every shortcut Jun declares for
// macOS and checks that no two meet on Linux, none needs Super, which the
// desktop takes, and none is Control with a letter alone, which the
// terminals' programs take.
func TestPlatformModsKeepShortcutsApart(t *testing.T) {
	mac := []keyCombo{
		{ui.Super, ui.KeyK}, {ui.Super | ui.Shift, ui.KeyD}, {ui.Super, ui.KeyO}, {ui.Super, ui.KeyT},
		{ui.Super, ui.KeyW}, {ui.Super, ui.KeyB}, {ui.Super | ui.Shift, ui.KeyN}, {ui.Super | ui.Shift, ui.KeyO},
		{ui.Super | ui.Shift, ui.KeyM}, {ui.Ctrl | ui.Super, ui.KeyH}, {ui.Ctrl | ui.Super, ui.Key0},
		{ui.Super, ui.KeyJ}, {ui.Super, ui.KeyEnter}, {ui.Super, ui.KeyP}, {ui.Super, ui.KeyEqual},
		{ui.Super, ui.KeyMinus}, {ui.Super, ui.Key0}, {ui.Super, ui.KeyComma}, {ui.Super, ui.KeyS},
		{ui.Super | ui.Shift, ui.KeyBracketRight}, {ui.Super | ui.Shift, ui.KeyBracketLeft},
		{ui.Super, ui.KeyBracketLeft}, {ui.Super, ui.KeyBracketRight},
		{ui.Super | ui.Alt, ui.KeyLeft}, {ui.Super | ui.Alt, ui.KeyRight}, {ui.Super | ui.Alt, ui.KeyUp}, {ui.Super | ui.Alt, ui.KeyDown},
		{ui.Super | ui.Alt, ui.KeyBracketRight}, {ui.Super | ui.Alt, ui.KeyBracketLeft},
		{ui.Ctrl | ui.Super, ui.KeyBracketRight}, {ui.Ctrl | ui.Super, ui.KeyBracketLeft},
		{ui.Ctrl, ui.KeyTab}, {ui.Ctrl | ui.Shift, ui.KeyTab},
	}
	for _, key := range digitKeys {
		mac = append(mac, keyCombo{ui.Super, key}, keyCombo{ui.Super | ui.Alt, key}, keyCombo{ui.Ctrl | ui.Super, key})
	}
	// The terminal's own keys on Linux.
	seen := map[keyCombo]keyCombo{
		{ui.Ctrl | ui.Shift, ui.KeyC}: {}, {ui.Ctrl | ui.Shift, ui.KeyV}: {}, {ui.Ctrl | ui.Shift, ui.KeyA}: {},
	}
	for _, m := range mac {
		k := combo(m.mods, m.key)
		if k.mods&ui.Super != 0 {
			t.Errorf("%v needs Super: %v", m, k)
		}
		if k.mods == ui.Ctrl && k.key >= ui.KeyA && k.key <= ui.KeyZ && k.key != ui.KeyS {
			t.Errorf("%v takes the terminals' Control+letter: %v", m, k)
		}
		if other, ok := seen[k]; ok {
			t.Errorf("%v and %v are both %v", m, other, k)
		}
		seen[k] = m
	}
}

func TestComboString(t *testing.T) {
	for k, want := range map[keyCombo]string{
		combo(ui.Super, ui.KeyK):          "Ctrl+Shift+K",
		combo(ui.Super|ui.Shift, ui.KeyD): "Ctrl+Alt+Shift+D",
		combo(ui.Ctrl|ui.Super, ui.Key0):  "Alt+Shift+0",
		combo(ui.Super, ui.Key3):          "Alt+3",
	} {
		if got := k.String(); got != want {
			t.Errorf("%v.String() = %q, want %q", k, got, want)
		}
	}
	if got := combo(ui.Super, ui.KeyK).accelerator(); got != "Ctrl+Shift+K" {
		t.Errorf("accelerator = %q", got)
	}
}
