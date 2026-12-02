package app

import "github.com/egoist/mygo/ui"

// platformMods is the modifiers of a shortcut written for macOS, with ⌘,
// on this platform: the same.
func platformMods(mods ui.Modifiers, _ ui.Key) ui.Modifiers { return mods }

// clickMod is the modifier that opens a click's target in a tab: ⌘.
const clickMod = ui.Super

// symbolKeys shows shortcuts with the symbols of macOS, as ⌘⇧N.
const symbolKeys = true

// onMac picks the text of macOS.
func onMac(mac, _ string) string { return mac }
