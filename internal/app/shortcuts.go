package app

import (
	"slices"
	"strings"

	"github.com/bencode/jun/internal/layout"
	"github.com/egoist/mygo/ui"
)

// lastTab is the index ⌘9 selects, following browsers and Ghostty.
const lastTab = -1

var digitKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}

// keyCombo is a shortcut: key, a letter or digit, pressed with exactly
// mods. Those shown in more than one place are named here, so that the
// bindings, menus, tooltips, the palette and the Keyboard Shortcuts panel
// agree.
type keyCombo struct {
	mods ui.Modifiers
	key  ui.Key
}

// combo is the shortcut written for macOS as mods+key, on this platform
// (platformMods).
func combo(mods ui.Modifiers, key ui.Key) keyCombo {
	return keyCombo{platformMods(mods, key), key}
}

// onShortcut declares the handler of the shortcut written for macOS as
// mods+key, on this platform.
func onShortcut(c *ui.Context, mods ui.Modifiers, key ui.Key, handler func()) {
	c.OnShortcut(platformMods(mods, key), key, handler)
}

var (
	commandPaletteKeys = combo(ui.Super, ui.KeyK)
	reviewChangesKeys  = combo(ui.Super|ui.Shift, ui.KeyD)
	openProjectKeys    = combo(ui.Super, ui.KeyO)
	newTerminalKeys    = combo(ui.Super, ui.KeyT)
	closeTabKeys       = combo(ui.Super, ui.KeyW)
	toggleSideKeys     = combo(ui.Super, ui.KeyB)
	newPerspectiveKeys = combo(ui.Super|ui.Shift, ui.KeyN)
	goToHeadingKeys    = combo(ui.Super|ui.Shift, ui.KeyO)
	noteKeys           = combo(ui.Super|ui.Shift, ui.KeyM)
	shelveProjectKeys  = combo(ui.Ctrl|ui.Super, ui.KeyH)
	shelfKeys          = combo(ui.Ctrl|ui.Super, ui.Key0)
)

// perspectiveKeys and projectKeys select the perspective or project at
// index; only the first nine have keys.
func perspectiveKeys(index int) (keyCombo, bool) { return digitCombo(ui.Super|ui.Alt, index) }
func projectKeys(index int) (keyCombo, bool)     { return digitCombo(ui.Ctrl|ui.Super, index) }

func digitCombo(mods ui.Modifiers, index int) (keyCombo, bool) {
	if index < 0 || index >= len(digitKeys) {
		return keyCombo{}, false
	}
	return combo(mods, digitKeys[index]), true
}

// modifierNames are the modifiers in the order shortcuts show them, with
// their native menus' names.
var modifierNames = []struct {
	mod          ui.Modifiers
	symbol, name string
}{{ui.Ctrl, "⌃", "Ctrl"}, {ui.Super, "⌘", "CmdOrCtrl"}, {ui.Alt, "⌥", "Alt"}, {ui.Shift, "⇧", "Shift"}}

// wordOrder is the order of modifiers written as words, as GTK writes
// them.
var wordOrder = []struct {
	mod  ui.Modifiers
	name string
}{{ui.Ctrl, "Ctrl"}, {ui.Super, "Super"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}}

// String shows the combo as menus do: ⌘⇧N on macOS, Ctrl+Shift+N
// elsewhere.
func (k keyCombo) String() string {
	if !symbolKeys {
		var parts []string
		for _, m := range wordOrder {
			if k.mods&m.mod != 0 {
				parts = append(parts, m.name)
			}
		}
		return strings.Join(append(parts, k.keyName()), "+")
	}
	var b strings.Builder
	for _, m := range modifierNames {
		if k.mods&m.mod != 0 {
			b.WriteString(m.symbol)
		}
	}
	return b.String() + k.keyName()
}

// accelerator is the combo for a native menu item, such as
// CmdOrCtrl+Shift+N.
func (k keyCombo) accelerator() string {
	var parts []string
	for _, m := range modifierNames {
		if k.mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, k.keyName()), "+")
}

func (k keyCombo) keyName() string {
	if k.key >= ui.Key0 && k.key <= ui.Key9 {
		return string(rune('0' + k.key - ui.Key0))
	}
	return string(rune('A' + k.key - ui.KeyA))
}

func (a *app) shortcuts(c *ui.Context) {
	onShortcut(c, newTerminalKeys.mods, newTerminalKeys.key, func() {
		if r := a.tabsTarget(); r != nil {
			a.newTerminal(r.ID)
		}
	})
	onShortcut(c, closeTabKeys.mods, closeTabKeys.key, func() {
		if a.peek.id != 0 {
			a.closePeek()
			return
		}
		if r := a.targetRegion(); r != nil && r.Active != 0 && !a.state.Fixed(r.ID) {
			a.closeView(r.ID, r.Active)
		}
	})
	// ⌘B, ⌘K, ⌘O and ⌘⇧D belong to the menu bar (applicationMenu), which
	// takes them before the view, dialogs open or not.
	onShortcut(c, peekKeys.mods, peekKeys.key, a.peekNext)
	if a.peek.id != 0 {
		onShortcut(c, ui.Super, ui.KeyEnter, a.openPeekedTab)
	}
	onShortcut(c, ui.Super, ui.KeyP, a.searchFiles)
	onShortcut(c, noteKeys.mods, noteKeys.key, a.noteHere)
	onShortcut(c, ui.Super, ui.KeyEqual, func() { a.setTextSize(a.textSize() + 1) })
	onShortcut(c, ui.Super|ui.Shift, ui.KeyEqual, func() { a.setTextSize(a.textSize() + 1) })
	onShortcut(c, ui.Super, ui.KeyMinus, func() { a.setTextSize(a.textSize() - 1) })
	onShortcut(c, ui.Super, ui.Key0, func() { a.setTextSize(defaultTextSize) })
	onShortcut(c, ui.Ctrl, ui.KeyTab, func() { a.cycleTab(1) })
	onShortcut(c, ui.Ctrl|ui.Shift, ui.KeyTab, func() { a.cycleTab(-1) })
	onShortcut(c, ui.Super|ui.Shift, ui.KeyBracketRight, func() { a.cycleTab(1) })
	onShortcut(c, ui.Super|ui.Shift, ui.KeyBracketLeft, func() { a.cycleTab(-1) })
	onShortcut(c, ui.Super, ui.KeyBracketLeft, a.routeBack)
	onShortcut(c, ui.Super, ui.KeyBracketRight, a.routeForward)
	onShortcut(c, ui.Super|ui.Alt, ui.KeyLeft, func() { a.focusDirection(focusLeft) })
	onShortcut(c, ui.Super|ui.Alt, ui.KeyRight, func() { a.focusDirection(focusRight) })
	onShortcut(c, ui.Super|ui.Alt, ui.KeyUp, func() { a.focusDirection(focusUp) })
	onShortcut(c, ui.Super|ui.Alt, ui.KeyDown, func() { a.focusDirection(focusDown) })
	onShortcut(c, ui.Super|ui.Alt, ui.KeyBracketRight, func() { a.cyclePerspective(1) })
	onShortcut(c, ui.Super|ui.Alt, ui.KeyBracketLeft, func() { a.cyclePerspective(-1) })
	onShortcut(c, newPerspectiveKeys.mods, newPerspectiveKeys.key, func() { a.openPerspectiveForm(0) })
	onShortcut(c, ui.Ctrl|ui.Super, ui.KeyBracketRight, func() { a.cycleProject(1) })
	onShortcut(c, ui.Ctrl|ui.Super, ui.KeyBracketLeft, func() { a.cycleProject(-1) })
	onShortcut(c, shelveProjectKeys.mods, shelveProjectKeys.key, a.shelveCurrentProject)
	onShortcut(c, shelfKeys.mods, shelfKeys.key, a.openShelf)
	for i, key := range digitKeys {
		tab := i
		if i == len(digitKeys)-1 {
			tab = lastTab
		}
		onShortcut(c, ui.Super, key, func() { a.selectTabAt(tab) })
		perspective, _ := perspectiveKeys(i)
		project, _ := projectKeys(i)
		onShortcut(c, perspective.mods, perspective.key, func() { a.selectPerspectiveAt(i) })
		onShortcut(c, project.mods, project.key, func() { a.selectProjectAt(i) })
	}
}

func (a *app) selectTabAt(index int) {
	r := a.targetRegion()
	if r == nil || len(r.Views) == 0 {
		return
	}
	views := a.state.Shown(r)
	if index == lastTab {
		index = len(views) - 1
	}
	if index < len(views) {
		a.selectTab(r, views[index].ID)
	}
}

func (a *app) cyclePerspective(delta int) {
	project := a.state.CurrentProject()
	if project == nil {
		return
	}
	index := slices.IndexFunc(project.Perspectives, func(p *layout.Perspective) bool { return p.ID == project.ActivePerspective })
	n := len(project.Perspectives)
	a.selectPerspective(project.Perspectives[(index+delta+n)%n].ID)
}

func (a *app) selectPerspectiveAt(index int) {
	if project := a.state.CurrentProject(); project != nil && index < len(project.Perspectives) {
		a.selectPerspective(project.Perspectives[index].ID)
	}
}

// cycleProject and selectProjectAt go by the rail's shown projects.
func (a *app) cycleProject(delta int) {
	shown := a.state.ShownProjects()
	n := len(shown)
	if n == 0 {
		return
	}
	index := slices.IndexFunc(shown, func(p *layout.Project) bool { return p.Name == a.state.ActiveProject })
	a.selectProject(shown[(index+delta+n)%n].Name)
}

func (a *app) selectProjectAt(index int) {
	if shown := a.state.ShownProjects(); index < len(shown) {
		a.selectProject(shown[index].Name)
	}
}

// submitKeys shows the keys that save a note or open the peeked tab: ⌘↩,
// Ctrl+Enter elsewhere.
func submitKeys() string { return onMac("⌘↩", "Ctrl+Enter") }
