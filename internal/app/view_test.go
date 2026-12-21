package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/bencode/jun/internal/layout"
	"github.com/egoist/mygo/ui"
)

// TestMain isolates app tests from the developer's real agent session
// histories; tests that need fixtures override these variables via t.Setenv.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "jun-app-test-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create test session dir: %v\n", err)
		os.Exit(1)
	}
	for _, env := range []string{
		"CODEX_HOME",
		"CLAUDE_CONFIG_DIR",
		"ANTIGRAVITY_APP_DATA_DIR",
		"PI_CODING_AGENT_DIR",
		"PI_CODING_AGENT_SESSION_DIR",
	} {
		if err := os.Setenv(env, dir); err != nil {
			_ = os.RemoveAll(dir)
			fmt.Fprintf(os.Stderr, "set %s: %v\n", env, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func testNewApp(t *testing.T) *app {
	t.Helper()
	shell := filepath.Join(t.TempDir(), "shell")
	// bash where there is one: dash, Ubuntu's sh, does not show a line
	// typed before its prompt again after it, so its output would follow
	// the prompt on the line.
	script := "#!/bin/sh\ncommand -v bash >/dev/null && exec bash --norc --noprofile -i\nexec /bin/sh -i\n"
	if err := os.WriteFile(shell, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
	t.Setenv("ENV", "")
	a := newApp(t.TempDir())
	a.settingsPath = filepath.Join(t.TempDir(), "settings.yaml")
	t.Cleanup(func() {
		if err := a.terminals.CloseAll(); err != nil {
			t.Error(err)
		}
	})
	return a
}

func contentLabel(a *app, v *layout.View) string {
	if session := a.sessionFor(v.ID); session != nil {
		return fmt.Sprintf("%s %d", a.text("Terminal content", "终端内容"), session.ID)
	}
	return a.title(v)
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func menu(t *testing.T, tt *ui.Tester, a *app, r *layout.Region, path ...string) {
	t.Helper()
	click(t, tt, fmt.Sprintf("%s %d", a.text("Region menu", "区域菜单"), r.ID))
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatal(err)
	}
}

func chooseTabMenu(t *testing.T, tt *ui.Tester, a *app, view *layout.View, path ...string) {
	t.Helper()
	if err := tt.RightClick(a.title(view)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatal(err)
	}
}

func perspectiveMenu(t *testing.T, tt *ui.Tester, path ...string) {
	t.Helper()
	click(t, tt, "Perspective")
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatal(err)
	}
}

func testApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := testNewApp(t)
	if err := a.state.AddProject("Jun", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	addColumn := func() {
		p := a.state.CurrentPerspective()
		if _, err := a.state.AddColumn(p.Columns[len(p.Columns)-1].ID); err != nil {
			t.Fatal(err)
		}
	}
	open := func(region *layout.Region, kind layout.ViewKind) {
		if _, err := a.state.OpenView(region.ID, kind, "Jun"); err != nil {
			t.Fatal(err)
		}
	}
	addColumn()
	open(a.state.CurrentPerspective().Columns[1], layout.ViewTerminal)
	if _, err := a.state.AddPerspective("Review"); err != nil {
		t.Fatal(err)
	}
	addColumn()
	review := a.state.CurrentPerspective()
	for i, source := range []string{"a", "b", "c"} {
		if _, err := a.state.OpenDiff(review.Columns[min(i, 1)].ID, "Jun", layout.DiffRef{Source: source}); err != nil {
			t.Fatal(err)
		}
	}
	open(review.Bottom, layout.ViewTerminal)
	if err := a.state.SelectPerspective(a.state.CurrentProject().Perspectives[0].ID); err != nil {
		t.Fatal(err)
	}
	// Most tests leave the side region aside; those about it show it.
	a.state.CurrentPerspective().SideVisible = false
	a.state.GlobalVisible = true
	a.restoreTerminals()
	return a, ui.NewTester(a.view, 1440, 900)
}

func TestRegionOpenMoveCloseAndFocus(t *testing.T) {
	a, tt := testApp(t)
	p := a.state.CurrentPerspective()
	left := p.Columns[0]
	right := p.Columns[1]
	menu(t, tt, a, left, "Open View", "New Terminal")
	opened := left.Views[len(left.Views)-1]
	if len(left.Views) != 2 || left.Active != opened.ID || !tt.Focused(contentLabel(a, opened)) {
		t.Fatal("New Terminal did not select/focus its content")
	}
	chooseTabMenu(t, tt, a, opened, "Move Tab To", "Jun / Work / Bottom Region")
	if !p.BottomVisible || p.Bottom.Active != opened.ID || !tt.Focused(contentLabel(a, opened)) {
		t.Fatal("move did not reveal/focus bottom")
	}
	chooseTabMenu(t, tt, a, opened, "Close Tab")
	if len(p.Bottom.Views) != 0 || !tt.Focused(fmt.Sprintf("Region menu %d", p.Bottom.ID)) {
		t.Fatal("close did not focus the emptied region")
	}
	click(t, tt, "Close "+a.title(right.Views[0]))
	if len(right.Views) != 0 || right.Active != 0 || !tt.Focused(fmt.Sprintf("Region menu %d", right.ID)) {
		t.Fatal("last close did not focus empty region")
	}
}

func TestAClickThatMovesALittleSelectsTheTab(t *testing.T) {
	a, tt := testApp(t)
	r := a.state.CurrentPerspective().Columns[0]
	if _, err := a.state.OpenView(r.ID, layout.ViewTerminal, "Jun"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	first := r.Views[0]
	tab, ok := tt.Find(a.title(first))
	if !ok || r.Active == first.ID {
		t.Fatalf("the first tab: %v, active %d", ok, r.Active)
	}
	x, y := tab.X+tab.W/2, tab.Y+tab.H/2
	tt.Press(x, y)
	tt.Move(x+6, y)
	tt.Release(x+6, y)
	tt.Frame()
	if r.Active != first.ID || r.Views[0] != first {
		t.Fatalf("active %d, want %d, in place: %v", r.Active, first.ID, r.Views[0] == first)
	}
}

func TestTabDragAndKeyboardSelection(t *testing.T) {
	a, tt := testApp(t)
	p := a.state.CurrentPerspective()
	left := p.Columns[0]
	right := p.Columns[1]
	view := left.Views[0]
	source, ok := tt.Find(a.title(view))
	if !ok {
		t.Fatal("missing source tab")
	}
	target, ok := tt.Find(a.title(right.Views[0]))
	if !ok {
		t.Fatal("missing target tab")
	}
	x, y := source.X+12, source.Y+12
	dx, dy := target.X+12, target.Y+12
	tt.Press(x, y)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(x+(dx-x)*f, y+(dy-y)*f)
	}
	tt.Release(dx, dy)
	if len(left.Views) != 0 || len(right.Views) != 2 || right.Views[0] != view || !tt.Focused(contentLabel(a, view)) {
		t.Fatal("drag did not move/select/focus tab")
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	if right.Active != right.Views[1].ID {
		t.Fatal("arrow key did not select next tab")
	}
	source, ok = tt.Find(a.title(view))
	if !ok {
		t.Fatal("moved tab disappeared")
	}
	target, ok = tt.Find("Drop a view here")
	if !ok {
		t.Fatal("empty region disappeared")
	}
	x, y = source.X+12, source.Y+12
	dx, dy = target.X+12, target.Y+12
	tt.Press(x, y)
	tt.Move(x+20, y+20)
	tt.Move(dx, dy)
	tt.Release(dx, dy)
	if left.Active != view.ID || len(right.Views) != 1 {
		t.Fatal("drop into empty body failed")
	}
}

func TestPerspectiveGlobalAndLanguage(t *testing.T) {
	a, tt := testApp(t)
	// The view bar ends the last column's tab bar, right of its region menu.
	p := a.state.CurrentPerspective()
	last, _ := tt.Find(fmt.Sprintf("Region menu %d", p.Columns[len(p.Columns)-1].ID))
	bar, _ := tt.Find("Perspective")
	toggle, _ := tt.Find("Hide Global")
	if bar.Y > 8 || bar.X < last.X+last.W || toggle.X < bar.X+bar.W {
		t.Fatalf("view bar %+v, Global toggle %+v, region menu %+v", bar, toggle, last)
	}
	perspectiveMenu(t, tt, "Review")
	if a.state.CurrentProject().ActivePerspective != a.state.CurrentProject().Perspectives[1].ID || !tt.HasText("Diff") {
		t.Fatal("Review did not render")
	}
	global := a.state.Global
	click(t, tt, "Hide Global")
	if a.state.GlobalVisible || tt.HasText("Agents") {
		t.Fatal("Global did not disappear")
	}
	click(t, tt, "Show Global")
	if !a.state.GlobalVisible || a.state.Global != global || !tt.HasText("Agents") {
		t.Fatal("Global did not restore")
	}
	a.prefs.Language = "zh"
	tt.Frame()
	if a.state.CurrentPerspective().Name != "Review" || !tt.HasText("不是 Git 仓库") {
		t.Fatal("Chinese labels missing")
	}
	menu(t, tt, a, a.state.CurrentPerspective().Columns[0], "打开视图", "新建终端")
	if a.state.CurrentPerspective().Columns[0].Views[1].Kind != layout.ViewTerminal {
		t.Fatal("translated action failed")
	}
}

func TestEmptyStartupAndColumnControls(t *testing.T) {
	empty := testNewApp(t)
	tt := ui.NewTester(empty.view, 1000, 640)
	if !tt.HasText("Open Project…") || len(empty.state.Projects) != 0 {
		t.Fatal("startup is not an empty project picker")
	}
	if _, ok := tt.Find("Perspective"); ok || !tt.HasText("Open Project…") {
		t.Fatal("Perspective should not show without a project")
	}
	click(t, tt, "Show Global")
	a, tt := testApp(t)
	p := a.state.CurrentPerspective()
	menu(t, tt, a, p.Columns[0], "Add Column to Right")
	if len(p.Columns) != 3 {
		t.Fatal("column not added")
	}
	// Global remains reachable even when each column has many overflowing tabs.
	for i := 0; i < 12; i++ {
		a.newTerminal(p.Columns[2].ID)
	}
	p.ColumnSplits[1] = 99
	tt.Frame()
	click(t, tt, "Hide Global")
	click(t, tt, "Show Global")
	p.ColumnSplits[1] = 50
	tt.Frame()
	menu(t, tt, a, p.Columns[2], "Remove This Column")
	if len(p.Columns) != 2 || len(p.Columns[1].Views) != 13 {
		t.Fatal("column removal lost tabs")
	}
	for _, v := range p.Columns[1].Views {
		if v.ID == p.Columns[1].Active && !tt.Focused(contentLabel(a, v)) {
			t.Fatal("removed column did not focus its destination")
		}
	}
}

func TestColumnMenusSurviveNarrowSplitsAndWindowResize(t *testing.T) {
	a, tt := testApp(t)
	p := a.state.CurrentPerspective()
	if _, err := a.state.AddColumn(p.Columns[len(p.Columns)-1].ID); err != nil {
		t.Fatal(err)
	}
	a.state.RailExpanded = true
	a.state.CenterPercent = 1
	p.ColumnSplits = []float32{1, 99}
	tt.Frame()
	tt.SetSize(1000, 640)
	divider, ok := tt.Find("Divider")
	if !ok {
		t.Fatal("missing column divider")
	}
	tt.Press(divider.X, 100)
	tt.Move(0, 100)
	tt.Release(0, 100)
	for _, r := range p.Columns {
		previous := len(r.Views)
		menu(t, tt, a, r, "Open View", "New Terminal")
		if len(r.Views) != previous+1 {
			t.Fatal("narrow region menu did not create a View")
		}
	}
	for len(p.Columns) > 1 {
		menu(t, tt, a, p.Columns[len(p.Columns)-1], "Remove This Column")
	}
	a.state.CenterPercent = 1
	tt.Frame()
	menu(t, tt, a, p.Columns[0], "Open View", "New Terminal")
	regionMenu, ok := tt.Find(fmt.Sprintf("Region menu %d", p.Columns[0].ID))
	if !ok {
		t.Fatal("missing region menu")
	}
	globalToggle, ok := tt.Find("Hide Global")
	if !ok || regionMenu.X+regionMenu.W > globalToggle.X {
		t.Fatal("Global toggle overlaps region menu")
	}
	perspectiveMenu(t, tt, "Review")
	if a.state.CurrentProject().ActivePerspective != a.state.CurrentProject().Perspectives[1].ID {
		t.Fatal("narrow perspective selector did not work")
	}
	click(t, tt, "Hide Global")
	click(t, tt, "Show Global")
}

func TestSideKeepsItsWidthAsGlobalMoves(t *testing.T) {
	a, tt := testApp(t)
	p := a.state.CurrentPerspective()
	p.SideVisible, a.state.GlobalVisible = true, true
	sideMenu := func() ui.Rect {
		tt.Frame()
		r, ok := tt.Find(fmt.Sprintf("Region menu %d", p.Side.ID))
		if !ok {
			t.Fatal("missing side region menu")
		}
		return r
	}
	before := sideMenu()
	a.state.CenterPercent = 60
	if after := sideMenu(); after.X != before.X || p.SideWidth != layout.DefaultSideWidth {
		t.Fatalf("side region moved from %v to %v as Global widened", before.X, after.X)
	}
}
