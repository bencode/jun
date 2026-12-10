package app

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bencode/jun/internal/config"
	"github.com/bencode/jun/internal/layout"
	"github.com/egoist/mygo/ui"
)

func globalApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt, _ := agentsApp(t)
	a.state.GlobalVisible = true
	a.toggleGlobalView(a.globalOf(layout.ViewTasks).ID) // the tests here are of two views
	tt.Frame()
	tt.Frame()
	return a, tt
}

func titles(t *testing.T, tt *ui.Tester) (ui.Rect, ui.Rect) {
	t.Helper()
	agents, ok := tt.Find("Agents")
	messages, shown := tt.Find("Messages")
	if !ok || !shown {
		t.Fatalf("Global shows %v", tt.Texts())
	}
	return agents, messages
}

func savedAndLoaded(t *testing.T, a *app) *layout.State {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(path, a.state); err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGlobalArrangesItsViews(t *testing.T) {
	a, tt := globalApp(t)
	agents, messages := titles(t, tt)
	if agents.Y != messages.Y || messages.X <= agents.X {
		t.Fatalf("side by side: agents %+v, messages %+v", agents, messages)
	}
	menu(t, tt, a, a.state.Global, "Stacked")
	tt.Frame()
	agents, messages = titles(t, tt)
	if agents.X != messages.X || messages.Y <= agents.Y {
		t.Fatalf("stacked: agents %+v, messages %+v", agents, messages)
	}
	if savedAndLoaded(t, a).GlobalArrange != layout.GlobalStacked {
		t.Fatal("the layout was not saved")
	}
}

func TestGlobalKeepsTheFocusAsItsViewsChange(t *testing.T) {
	a, tt := globalApp(t)
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Frame()
	menu(t, tt, a, a.state.Global, "Stacked")
	tt.Frame()
	tt.Frame()
	if !tt.Focused("Agents") {
		t.Fatal("changing the layout lost the focus")
	}

	// Hiding the view in focus gives it to the next, which has the menu now.
	menu(t, tt, a, a.state.Global, "Agents")
	tt.Frame()
	tt.Frame()
	if !tt.Focused("Messages") || tt.HasText("No agents running") {
		t.Fatalf("Global shows %v", tt.Texts())
	}

	// The last view hides Global, and the focus leaves it.
	menu(t, tt, a, a.state.Global, "Messages")
	tt.Frame()
	tt.Frame()
	if a.state.GlobalVisible || a.activeRegion == a.state.Global.ID {
		t.Fatalf("Global visible %v, active region %d", a.state.GlobalVisible, a.activeRegion)
	}
}

func TestCycleTabSkipsHiddenViews(t *testing.T) {
	a, tt := globalApp(t)
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Frame()
	a.cycleTab(1)
	tt.Frame()
	tt.Frame()
	if !tt.Focused("Messages") || a.state.Global.Active != a.globalOf(layout.ViewMessages).ID {
		t.Fatal("the shortcut did not move to Messages")
	}
	a.toggleGlobalView(a.globalOf(layout.ViewAgents).ID)
	tt.Frame()
	a.cycleTab(1)
	if a.state.Global.Active != a.globalOf(layout.ViewMessages).ID {
		t.Fatal("the shortcut went to a hidden view")
	}
}

func TestNumberedTabsCountTheViewsShown(t *testing.T) {
	a, tt := globalApp(t)
	messages := a.globalOf(layout.ViewMessages)
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	a.toggleGlobalView(a.globalOf(layout.ViewAgents).ID)
	tt.Frame()
	tt.Frame()
	a.selectTabAt(0)
	tt.Frame()
	tt.Frame()
	if a.state.Global.Active != messages.ID || a.pendingFocus != 0 {
		t.Fatalf("active %d, pending focus %d", a.state.Global.Active, a.pendingFocus)
	}
	a.selectTabAt(lastTab)
	if a.state.Global.Active != messages.ID {
		t.Fatal("the last tab was a hidden view")
	}
}

func TestDraggingBetweenGlobalsViews(t *testing.T) {
	a, tt := globalApp(t)
	_, messages := titles(t, tt)
	before := a.globalOf(layout.ViewAgents).Share
	tt.Press(messages.X-1, 300)
	tt.Move(messages.X-101, 300)
	tt.Release(messages.X-101, 300)
	tt.Frame()
	share := a.globalOf(layout.ViewAgents).Share
	width := a.globalOf(layout.ViewAgents).Width
	if share >= before {
		t.Fatalf("Agents' share went from %v to %v", before, share)
	}
	if got := savedAndLoaded(t, a).Global.Views[slices.IndexFunc(a.state.Global.Views, func(v *layout.View) bool { return v.Kind == layout.ViewAgents })]; got.Share != share || got.Width != width || width <= 0 {
		t.Fatalf("saved %+v, dragged to share %v, width %v", got, share, width)
	}
	a.toggleGlobalArrange()
	tt.Frame()
	tt.Frame()
	if a.globalOf(layout.ViewAgents).Share != share {
		t.Fatal("the other layout has another share")
	}
}

func TestGlobalKeepsDraggedWidthAsItsRoomChanges(t *testing.T) {
	a, tt := globalApp(t)
	_, messages := titles(t, tt)
	tt.Press(messages.X-1, 300)
	tt.Move(messages.X-71, 300)
	tt.Release(messages.X-71, 300)
	tt.Frame()
	agents, messages := titles(t, tt)
	width, right := messages.X-agents.X, messages.W

	// Moving Global's outer edge gives the extra room to Messages.
	tt.Press(agents.X-1, 300)
	tt.Move(agents.X-101, 300)
	tt.Release(agents.X-101, 300)
	tt.Frame()
	agents, messages = titles(t, tt)
	if math.Abs(float64(messages.X-agents.X-width)) > 1 || messages.W < right+90 {
		t.Fatalf("outer drag: left width %v (was %v), right %v (was %v)", messages.X-agents.X, width, messages.W, right)
	}

	resize(tt, 1800, 900)
	agents, messages = titles(t, tt)
	if math.Abs(float64(messages.X-agents.X-width)) > 1 {
		t.Fatalf("window resize: left width %v, want %v", messages.X-agents.X, width)
	}
	resize(tt, 1000, 640)
	agents, messages = titles(t, tt)
	if messages.X-agents.X >= width || messages.W < minimumRegionWidth {
		t.Fatalf("narrow window: agents %+v, messages %+v", agents, messages)
	}
	resize(tt, 1800, 900)
	agents, messages = titles(t, tt)
	if math.Abs(float64(messages.X-agents.X-width)) > 1 {
		t.Fatalf("restored room: left width %v, want %v", messages.X-agents.X, width)
	}

	a.toggleGlobalView(a.globalOf(layout.ViewMessages).ID)
	tt.Frame()
	a.state = savedAndLoaded(t, a)
	a.toggleGlobalView(a.globalOf(layout.ViewMessages).ID)
	tt.Frame()
	tt.Frame()
	agents, messages = titles(t, tt)
	if math.Abs(float64(messages.X-agents.X-width)) > 1 {
		t.Fatalf("shown after reload: left width %v, want %v", messages.X-agents.X, width)
	}
}

func TestGlobalKeepsItsColumnsUsableAndTheirShares(t *testing.T) {
	a, tt := globalApp(t)
	resize(tt, 1000, 640)
	agents, messages := titles(t, tt)
	if messages.X-agents.X < minimumRegionWidth || messages.W < minimumRegionWidth {
		t.Fatalf("columns at %+v and %+v", agents, messages)
	}
	if a.globalOf(layout.ViewAgents).Share != 60 {
		t.Fatalf("a small room changed Agents' share to %v", a.globalOf(layout.ViewAgents).Share)
	}
}

func TestOpeningGlobalsMenuKeepsTheActiveView(t *testing.T) {
	a, tt := globalApp(t)
	a.selectTab(a.state.Global, a.globalOf(layout.ViewMessages).ID)
	tt.Frame()
	tt.Frame()
	click(t, tt, fmt.Sprintf("Region menu %d", a.state.Global.ID))
	tt.Frame()
	tt.CloseMenu()
	tt.Frame()
	if a.state.Global.Active != a.globalOf(layout.ViewMessages).ID {
		t.Fatal("the menu, on the first view, made it the active one")
	}
}

func TestADividerThatCannotMoveLeavesTheShares(t *testing.T) {
	a, tt := globalApp(t)
	resize(tt, 800, 640)
	_, messages := titles(t, tt)
	if messages.W >= minimumRegionWidth {
		t.Fatalf("Global has room: %+v", messages)
	}
	for range 2 {
		tt.Press(messages.X-1, 300)
		tt.Move(messages.X-41, 300)
		tt.Release(messages.X-41, 300)
		tt.Frame()
	}
	if a.globalOf(layout.ViewAgents).Share != 60 {
		t.Fatalf("Agents' share is %v", a.globalOf(layout.ViewAgents).Share)
	}
}

func TestPeekNeedsNoAgentsView(t *testing.T) {
	a, tt := globalApp(t)
	a.toggleGlobalView(a.globalOf(layout.ViewAgents).ID)
	tt.Frame()
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.KeyJ), ui.KeyJ)
	tt.Frame()
	if a.peek.id == 0 {
		t.Fatal("⌘J peeked nothing with Agents hidden")
	}
}

func TestEveryViewOfGlobalHasACommand(t *testing.T) {
	a, tt := globalApp(t)
	commands := a.commands()
	for _, title := range []string{"Toggle Agents", "Toggle Tasks", "Toggle Messages", "Toggle Schedules", "Toggle Global Layout"} {
		if !slices.ContainsFunc(commands, func(p paletteItem) bool { return p.title == title }) {
			t.Fatalf("no command %q", title)
		}
	}
	if a.globalOf(layout.ViewSchedules).Show {
		t.Fatal("Schedules should start hidden by default")
	}
	i := slices.IndexFunc(commands, func(p paletteItem) bool { return p.title == "Toggle Messages" })
	commands[i].run()
	tt.Frame()
	if a.globalOf(layout.ViewMessages).Show {
		t.Fatal("the command did not hide Messages")
	}
}
