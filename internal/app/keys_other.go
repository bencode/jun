//go:build !darwin

package app

import "github.com/egoist/mygo/ui"

// platformMods is the modifiers of a shortcut written for macOS, with ⌘,
// on Linux, where the desktop takes Super for itself and Control alone
// belongs to the programs in the terminals. As in GNOME Terminal and
// Ghostty there:
//
//	⌘K      Ctrl+Shift+K     ⌘1–⌘9   Alt+1–Alt+9
//	⌘⇧D     Ctrl+Alt+Shift+D ⌘= ⌘− ⌘0 ⌘, ⌘S ⌘↩   Ctrl
//	⌘⌥→     Ctrl+Alt+→
//	⌃⌘]     Alt+Shift+]
func platformMods(mods ui.Modifiers, key ui.Key) ui.Modifiers {
	if mods&ui.Super == 0 {
		return mods
	}
	rest := mods &^ ui.Super
	switch {
	case rest == 0 && key >= ui.Key1 && key <= ui.Key9:
		return ui.Alt
	case rest&^ui.Shift == 0 && (key == ui.KeyEqual || key == ui.KeyMinus || key == ui.Key0 ||
		key == ui.KeyComma || key == ui.KeyS || key == ui.KeyEnter):
		return ui.Ctrl | rest
	case rest == 0:
		return ui.Ctrl | ui.Shift
	case rest == ui.Shift:
		return ui.Ctrl | ui.Alt | ui.Shift
	case rest == ui.Alt:
		return ui.Ctrl | ui.Alt
	case rest == ui.Ctrl:
		return ui.Alt | ui.Shift
	}
	return rest | ui.Ctrl
}

// clickMod is the modifier that opens a click's target in a tab: Control,
// as a link opens with Control+click.
const clickMod = ui.Ctrl

// symbolKeys is false: shortcuts show as Ctrl+Shift+N.
const symbolKeys = false

// onMac picks the text of other platforms.
func onMac(_, other string) string { return other }
