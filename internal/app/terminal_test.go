package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/config"
	"github.com/bencode/jun/internal/layout"
	"github.com/egoist/mygo/ui"
)

func waitTerminal(t *testing.T, tt *ui.Tester, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for terminal")
		}
		time.Sleep(10 * time.Millisecond)
		if tt != nil {
			tt.Frame()
		}
	}
}

func TestTerminalSurvivesCloseReopenAndProjectSwitch(t *testing.T) {
	a, tt := testApp(t)
	r := a.state.CurrentPerspective().Columns[0]
	view := r.Views[0]
	session := a.sessionFor(view.ID)
	a.focusRegion(r.ID)
	tt.Frame()
	tt.Type("printf '\\nLIVE:%s\\n' \"$$\"")
	tt.Key(0, ui.KeyEnter)
	waitTerminal(t, tt, func() bool { return strings.Contains(session.Terminal.Text(), "\nLIVE:") })
	cwdB := t.TempDir()
	if err := a.state.AddProject("Brain", cwdB); err != nil {
		t.Fatal(err)
	}
	a.restoreTerminals()
	a.selectProject("Brain")
	tt.Frame()
	if a.sessionFor(view.ID) != session || session.ProjectName != "Jun" {
		t.Fatal("project switch changed the terminal's ownership")
	}
	brain := a.state.CurrentPerspective().Columns[0]
	a.newTerminal(brain.ID)
	opened := brain.Views[len(brain.Views)-1]
	if s := a.sessionFor(opened.ID); s.CWD != cwdB || s.ProjectName != "Brain" {
		t.Fatal("new terminal used the wrong project")
	}
	a.selectProject("Jun")
	a.agents[session.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle} // non-empty terminal survives close
	a.closeView(r.ID, view.ID)
	session.Terminal.Send([]byte("printf '\\nSTILL_ALIVE\\n'\n"))
	waitTerminal(t, tt, func() bool { return strings.Contains(session.Terminal.Text(), "\nSTILL_ALIVE\n") })
	label := fmt.Sprintf("%s · #%d", a.sessionTitle(session), session.ID)
	menu(t, tt, a, r, "Reopen Terminal", label)
	reopened := r.Views[len(r.Views)-1]
	if reopened.ID == view.ID || a.sessionFor(reopened.ID) != session || !tt.Focused(contentLabel(a, reopened)) {
		t.Fatal("reopen did not reuse the session and focus its content")
	}
	a.selectPerspective(a.state.CurrentProject().Perspectives[1].ID)
	tt.Frame()
	session.Terminal.Send([]byte("printf '\\nREVIEW_ALIVE\\n'\n"))
	waitTerminal(t, tt, func() bool { return strings.Contains(session.Terminal.Text(), "\nREVIEW_ALIVE\n") })
	a.selectPerspective(a.state.CurrentProject().Perspectives[0].ID)
	a.closeView(r.ID, reopened.ID)
	a.reopenTerminal(r.ID, session.ID)
	reopened = r.Views[len(r.Views)-1]
	session.Terminal.Send([]byte("exit 9\n"))
	waitTerminal(t, tt, func() bool { return a.terminals.Get(session.ID) == nil })
	if slices.Contains(r.Views, reopened) {
		t.Fatal("nonzero exit kept the reopened tab")
	}
}

func TestStartupDropsSavedTerminalViewsAndKeepsOtherTabs(t *testing.T) {
	a, _ := testApp(t)
	a.newTerminal(a.state.CurrentPerspective().Columns[1].ID)
	if _, err := a.state.OpenFile(a.state.CurrentPerspective().Columns[0].ID, "Jun", layout.FileRef{Source: "main", Path: "README.md"}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.state.AddPerspective("Investigation"); err != nil {
		t.Fatal(err)
	}
	a.newTerminal(a.state.CurrentPerspective().Bottom.ID)
	a.state.CurrentPerspective().BottomVisible = false
	if err := a.state.AddProject("Brain", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	a.state.GlobalVisible = false
	path := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(path, a.state); err != nil {
		t.Fatal(err)
	}
	restored := testNewApp(t)
	restored.restoreConfig(path)
	if len(restored.terminalViews()) != 0 || len(restored.bindings) != 0 || len(restored.terminals.All()) != 0 {
		t.Fatalf("saved terminals restored: views=%d bindings=%d sessions=%d", len(restored.terminalViews()), len(restored.bindings), len(restored.terminals.All()))
	}
	if restored.state.GlobalVisible || restored.state.ActiveProject != "Brain" {
		t.Fatal("restore changed layout selection")
	}
	jun := restored.project("Jun")
	if jun == nil || len(jun.Perspectives[0].Columns[0].Views) != 1 || jun.Perspectives[0].Columns[0].Views[0].Kind != layout.ViewFile {
		t.Fatalf("non-terminal tab not preserved: %+v", jun)
	}
}

func TestMissingTerminalDirectoryCanRetryWithoutAddingView(t *testing.T) {
	a := testNewApp(t)
	cwd := filepath.Join(t.TempDir(), "missing")
	if err := a.state.AddProject("Jun", cwd); err != nil {
		t.Fatal(err)
	}
	a.restoreTerminals()
	r := a.state.CurrentPerspective().Columns[0]
	view := r.Views[0]
	if a.sessionFor(view.ID) != nil || a.terminalErrors[view.ID] == nil {
		t.Fatal("missing directory did not preserve failed view")
	}
	tt := ui.NewTester(a.view, 1000, 640)
	if !tt.HasText("Terminal could not start") {
		t.Fatal("failure is not visible")
	}
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "Retry")
	if len(r.Views) != 1 || a.sessionFor(view.ID) == nil || a.terminalErrors[view.ID] != nil {
		t.Fatal("retry duplicated view or failed to attach")
	}
	if !tt.Focused(contentLabel(a, view)) {
		t.Fatal("retry did not focus terminal")
	}
}

func TestTerminalInputCompositionClipboardAndResize(t *testing.T) {
	a := testNewApp(t)
	a.projectForm.name, a.projectForm.path = "Jun", t.TempDir()
	a.submitProject()
	tt := ui.NewTester(a.view, 1200, 800)
	view := a.state.CurrentPerspective().Columns[0].Views[0]
	term := a.sessionFor(view.ID).Terminal
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("terminal output: %q", term.Text())
		}
	})
	waitTerminal(t, tt, func() bool { return strings.Contains(term.Text(), "$") })
	active, disabled := tt.TextInputActive()
	if !active || disabled {
		t.Fatal("terminal does not accept input method composition")
	}
	tt.Type("printf '\\n%s\\n' '")
	tt.Compose("zhongwen", 5)
	tt.Type("中文")
	tt.Type("'")
	tt.Key(0, ui.KeyEnter)
	waitTerminal(t, tt, func() bool { return strings.Contains(term.Text(), "\n中文\n") })
	tt.SetClipboard("printf '\\nPASTE_OK\\n'")
	tt.Key(platformMods(ui.Super, ui.KeyV), ui.KeyV)
	tt.Key(0, ui.KeyEnter)
	waitTerminal(t, tt, func() bool { return strings.Contains(term.Text(), "\nPASTE_OK\n") })
	tt.Key(platformMods(ui.Super, ui.KeyA), ui.KeyA)
	tt.Key(platformMods(ui.Super, ui.KeyC), ui.KeyC)
	if !strings.Contains(tt.Clipboard(), "PASTE_OK") {
		t.Fatal("terminal copy did not reach clipboard")
	}
	cols, rows := term.Size()
	tt.SetSize(1000, 640)
	nextCols, nextRows := term.Size()
	if nextCols >= cols || nextRows >= rows {
		t.Fatal("terminal did not resize with view")
	}
}

func TestClosingIdleEmptyShellEndsItWhileBusyShellSurvives(t *testing.T) {
	a, tt := testApp(t)
	col0 := a.state.CurrentPerspective().Columns[0]
	col1 := a.state.CurrentPerspective().Columns[1]

	// 1. Idle empty shell closed via UI closeView ends immediately.
	idleView := col0.Views[0]
	idleSession := a.sessionFor(idleView.ID)
	shellOf(t, idleSession)
	waitTerminal(t, tt, func() bool { return strings.Contains(idleSession.Terminal.Text(), "$") })
	a.closeView(col0.ID, idleView.ID)
	waitTerminal(t, tt, func() bool { return idleSession.Exited() })
	a.reapExitedTerminals(0)
	if a.terminals.Get(idleSession.ID) != nil {
		t.Fatal("idle empty shell stayed running after closeView")
	}

	// 2. Shell running a foreground command survives UI closeView for Reopen Terminal.
	busyView := col1.Views[0]
	busySession := a.sessionFor(busyView.ID)
	shellOf(t, busySession)
	busySession.Terminal.Send([]byte("sleep 60\n"))
	waitTerminal(t, tt, func() bool { return !a.isIdleShell(busySession) })
	a.closeView(col1.ID, busyView.ID)
	tt.Frame()
	if busySession.Exited() || a.terminals.Get(busySession.ID) == nil {
		t.Fatal("busy shell was ended on closeView")
	}

	// 3. closeViewKeepSession (used by `jun tool close terminal:`) keeps even an idle shell alive.
	a.newTerminal(col0.ID)
	keptView := col0.Views[len(col0.Views)-1]
	keptSession := a.sessionFor(keptView.ID)
	shellOf(t, keptSession)
	waitTerminal(t, tt, func() bool { return strings.Contains(keptSession.Terminal.Text(), "$") })
	a.closeViewKeepSession(col0.ID, keptView.ID)
	tt.Frame()
	if keptSession.Exited() || a.terminals.Get(keptSession.ID) == nil {
		t.Fatal("closeViewKeepSession ended an idle shell")
	}
}
