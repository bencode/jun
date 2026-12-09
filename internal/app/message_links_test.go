package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

func TestAMessageTakesTheUserToItsTerminal(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	var s *terminal.Session
	for _, session := range sessions {
		if !a.terminalOnScreen(session.ID) {
			s = session
		}
	}
	if s == nil {
		t.Fatal("every agent's terminal shows")
	}
	link(t, a, sessions[0], "It waits", target(tool.TargetTerminal, s.ID, ""))
	a.messages = append(a.messages, message{ID: 99, Time: time.Now(), Text: "Of an ended terminal",
		Project: a.state.CurrentProject(), Link: target(tool.TargetTerminal, 999, "")})
	tt.Frame()
	if err := tt.Click("Of an ended terminal"); err != nil {
		t.Fatal(err)
	}
	if a.peek.id != 0 || a.errorOpen {
		t.Fatalf("an ended terminal's message: peek %d, error %q", a.peek.id, a.errorMessage)
	}
	if err := tt.Click("It waits"); err != nil {
		t.Fatal(err)
	}
	if a.peek.id != s.ID {
		t.Fatalf("peeking terminal %d", a.peek.id)
	}
	tt.Frame()
	if err := tt.Click("It waits"); err != nil { // a double click, which the row's button keeps from the list
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 {
		t.Fatalf("clicked again, it still peeks terminal %d", a.peek.id)
	}

	tt.Frame()
	if err := tt.ClickWith(clickMod, "It waits"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 || !a.terminalOnScreen(s.ID) {
		t.Fatalf("⌘-click: peek %d, on screen %v", a.peek.id, a.terminalOnScreen(s.ID))
	}

	// ⌘W closes no tab of the column from Global.
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tabs := len(a.state.CurrentPerspective().Columns[0].Views)
	tt.Key(platformMods(ui.Super, ui.KeyW), ui.KeyW)
	tt.Frame()
	if len(a.state.CurrentPerspective().Columns[0].Views) != tabs {
		t.Fatal("⌘W closed a tab of the column")
	}

	delete(a.agents, s.ID)
	a.revealSession(sessions[0].ID)
	tt.Frame()
	if err := tt.Click("It waits"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 || !a.terminalOnScreen(s.ID) {
		t.Fatalf("a terminal running no agent: peek %d, on screen %v", a.peek.id, a.terminalOnScreen(s.ID))
	}
}

func fileTabs(a *app, path string) []*layout.View {
	var views []*layout.View
	for _, p := range a.state.Projects {
		for _, perspective := range p.Perspectives {
			for _, r := range perspective.Columns {
				for _, v := range r.Views {
					if v.File != nil && v.File.Path == filepath.Base(path) {
						views = append(views, v)
					}
				}
			}
		}
	}
	return views
}

func TestAMessageKeepsAResourceToOneTab(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	dir, _ := brain(t, a)
	notes := writeFile(t, filepath.Join(dir, "notes.md"))
	link(t, a, sessions[0], "The report", target(tool.TargetFile, 0, notes))
	tt.Frame()

	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if views := fileTabs(a, notes); a.state.ActiveProject != "Brain" || len(views) != 1 || views[0].ProjectName != "Brain" {
		t.Fatalf("in %s: %+v", a.state.ActiveProject, views)
	}

	a.selectProject("Jun")
	tt.Frame()
	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if views := fileTabs(a, notes); a.state.ActiveProject != "Brain" || len(views) != 1 {
		t.Fatalf("back in %s: %+v", a.state.ActiveProject, views)
	}

	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	if !a.errorOpen {
		t.Fatal("a file gone since says nothing")
	}
}

func TestAMessageKeepsADiffToOneTab(t *testing.T) {
	a := testNewApp(t)
	if err := a.state.AddProject("Jun", gitRepo(t)); err != nil {
		t.Fatal(err)
	}
	a.state.GlobalVisible = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	project := a.state.CurrentProject()
	s, err := a.terminals.Create("Jun", project.CWD, nil)
	if err != nil {
		t.Fatal(err)
	}
	diff := target(tool.TargetDiff, s.ID, "")
	onUI := func(fn func()) bool { fn(); return true }
	a.awaitRepo(nil, onUI, diff, func() bool { return false })
	link(t, a, s, "Look at the changes", diff)
	tt.Frame()
	if !tt.HasText(fmt.Sprintf("#%d Jun · Diff", s.ID)) {
		t.Fatalf("no tag in %v", tt.Texts())
	}
	diffs := func() int {
		count := 0
		for _, r := range a.state.CurrentPerspective().Columns {
			for _, v := range r.Views {
				if v.Diff != nil {
					count++
				}
			}
		}
		return count
	}
	for range 2 {
		if err := tt.Click("Look at the changes"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.errorOpen || diffs() != 1 {
			t.Fatalf("%d Diffs, error %q", diffs(), a.errorMessage)
		}
	}
}
