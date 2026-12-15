package app

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"syscall"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
)

func (a *app) newTerminal(target layout.RegionID) {
	p := a.state.CurrentProject()
	if p == nil {
		return
	}
	if _, err := a.state.OpenView(target, layout.ViewTerminal, p.Name); err != nil {
		a.report(err)
		return
	}
	a.layoutChanged()
	a.focusRegion(target)
	r := a.state.Region(target)
	a.report(a.startTerminal(r.Views[len(r.Views)-1]))
}

func (a *app) moveView(view layout.ViewID, target layout.RegionID, before layout.ViewID) {
	err := a.state.MoveView(view, target, before)
	a.report(err)
	if err == nil {
		a.layoutChanged()
		a.focusRegion(target)
	}
}

func (a *app) closeView(region layout.RegionID, view layout.ViewID) {
	a.closeTab(region, view, true)
}

// closeViewKeepSession closes the tab without ending an underlying idle shell,
// preserving `jun tool close terminal:<id>`'s contract.
func (a *app) closeViewKeepSession(region layout.RegionID, view layout.ViewID) {
	a.closeTab(region, view, false)
}

func (a *app) closeTab(region layout.RegionID, view layout.ViewID, endIdleShell bool) {
	r := a.state.Region(region)
	i := -1
	if r != nil {
		i = slices.IndexFunc(r.Views, func(v *layout.View) bool { return v.ID == view })
	}
	if i < 0 {
		a.report(fmt.Errorf("view %d is not in region %d", view, region))
		return
	}
	v := r.Views[i]
	if v.Kind == layout.ViewSettings && a.closingSettings(view) {
		a.confirm(a.text("Discard Settings Changes?", "放弃设置的修改？"),
			a.text("The settings file keeps what was last saved.", "设置文件保留上次保存的内容。"),
			a.text("Discard", "放弃"), func() {
				a.settingsTab = nil
				a.closeKnownView(region, view)
			})
		return
	}
	var idleShell *terminal.Session
	if endIdleShell && v.Kind == layout.ViewTerminal {
		if s := a.sessionFor(view); s != nil && !s.Exited() {
			if _, hasAgent := a.agents[s.ID]; !hasAgent {
				if _, isLoop := a.loops[s.ID]; !isLoop && a.isIdleShell(s) {
					idleShell = s
				}
			}
		}
	}
	a.closeKnownView(region, view)
	if idleShell != nil {
		if pid, ok := idleShell.ShellPID(); ok {
			if err := syscall.Kill(-pid, syscall.SIGHUP); err != nil && !errors.Is(err, syscall.ESRCH) {
				log.Printf("Jun: end idle shell %d: %v", idleShell.ID, err)
			}
		}
	}
}

// isIdleShell reports whether s is a running shell with no foreground child.
// Fails safe (false) if its tty or foreground process cannot be determined.
func (a *app) isIdleShell(s *terminal.Session) bool {
	pid, ok := s.ShellPID()
	if !ok {
		return false
	}
	tty, ok := a.ttys[s.ID]
	if !ok {
		byPID, err := agent.TTYs([]int{pid})
		if err != nil {
			return false
		}
		tty, ok = byPID[pid]
		if !ok {
			return false
		}
		a.ttys[s.ID] = tty
	}
	busy, err := agent.Busy(map[string]int{tty: pid})
	return err == nil && len(busy) == 0
}

// closeKnownView closes a view that is in the region. Focusing the region
// is no move, so what lies ahead in the route history stays.
func (a *app) closeKnownView(region layout.RegionID, view layout.ViewID) {
	a.quietly(func() {
		err := a.state.CloseView(view)
		a.report(err)
		if err == nil {
			a.layoutChanged()
			delete(a.scroll, view)
			delete(a.bindings, view)
			delete(a.terminalErrors, view)
			delete(a.unreadViews, view)
			if a.countSettingsViews(0) == 0 {
				a.settingsTab = nil // the next settings tab reads the file anew
			}
			a.focusRegion(region)
		}
	})
}

func (a *app) report(err error) {
	if err == nil {
		return
	}
	log.Printf("Jun: %v", err)
	a.errorMessage = err.Error()
	a.errorOpen = true
	if a.window != nil {
		a.window.Invalidate()
	}
}

func (a *app) selectProject(name string) {
	previous := a.state.ActiveProject
	if err := a.state.SelectProject(name); err != nil {
		a.report(err)
		return
	}
	if previous != name {
		a.layoutChanged()
	}
	a.focusCurrentPerspective()
	a.checkCurrentDirectory()
}

func (a *app) toggleGlobal() {
	a.state.GlobalVisible = !a.state.GlobalVisible
	if !a.state.GlobalVisible && a.activeRegion == a.state.Global.ID {
		a.focusCurrentPerspective()
	}
	a.layoutChanged()
}

// toggleGlobalView shows or hides a view of Global.
func (a *app) toggleGlobalView(id layout.ViewID) {
	if err := a.state.ToggleGlobalView(id); err != nil {
		a.report(err)
		return
	}
	a.globalChanged()
}

func (a *app) toggleGlobalArrange() {
	a.state.ToggleGlobalArrange()
	a.globalChanged()
}

// globalChanged follows a change of what Global shows or how, which builds
// its views anew, so the focus in them has to come back.
func (a *app) globalChanged() {
	a.layoutChanged()
	if a.activeRegion != a.state.Global.ID || a.peek.id != 0 {
		return
	}
	if !a.state.GlobalVisible {
		a.focusCurrentPerspective()
		return
	}
	a.focusRegion(a.state.Global.ID)
}

// toggleSide shows or hides the current perspective's side region; hiding
// it while focused focuses the first column.
func (a *app) toggleSide() {
	p := a.state.CurrentPerspective()
	if p == nil {
		return
	}
	p.SideVisible = !p.SideVisible
	if !p.SideVisible && a.activeRegion == p.Side.ID {
		a.focusCurrentPerspective()
	}
	a.layoutChanged()
}

func (a *app) selectPerspective(id layout.PerspectiveID) {
	if p := a.state.CurrentProject(); p != nil && p.ActivePerspective == id {
		if r := a.targetRegion(); r != nil {
			a.focusRegion(r.ID)
		}
		return
	}
	if err := a.state.SelectPerspective(id); err != nil {
		a.report(err)
		return
	}
	a.layoutChanged()
	a.focusCurrentPerspective()
}

func (a *app) addColumn(after layout.RegionID) {
	id, err := a.state.AddColumn(after)
	if err != nil {
		a.report(err)
		return
	}
	a.layoutChanged()
	a.focusRegion(id)
}

func (a *app) removeColumn(id layout.RegionID) {
	target, err := a.state.RemoveColumn(id)
	if err != nil {
		a.report(err)
		return
	}
	a.layoutChanged()
	a.focusRegion(target)
}

func (a *app) setBottomVisible(bottom layout.RegionID, visible bool) {
	p := a.state.CurrentPerspective()
	if p == nil || p.Bottom.ID != bottom {
		a.report(fmt.Errorf("bottom region not in current perspective: %d", bottom))
		return
	}
	if p.BottomVisible != visible {
		p.BottomVisible = visible
		a.layoutChanged()
	}
	if !visible && a.activeRegion == bottom {
		a.focusCurrentPerspective()
		return
	}
	if r := a.targetRegion(); r != nil {
		a.focusRegion(r.ID)
	}
}

// dropViews forgets what Jun keeps for views removed from the layout,
// returning the sessions they showed.
func (a *app) dropViews(views []*layout.View) []terminal.ID {
	var sessions []terminal.ID
	for _, v := range views {
		if id, ok := a.bindings[v.ID]; ok {
			sessions = append(sessions, id)
		}
		delete(a.bindings, v.ID)
		delete(a.scroll, v.ID)
		delete(a.terminalErrors, v.ID)
		delete(a.agentViews, v.ID)
		delete(a.trees, v.ID)
		delete(a.fileViews, v.ID)
		delete(a.sessionViews, v.ID)
		delete(a.skillViews, v.ID)
		delete(a.transcripts, v.ID)
		delete(a.diffs, v.ID)
		delete(a.reviewViews, v.ID)
		delete(a.jumps, v.ID)
		delete(a.drafts, v.ID)
		maps.DeleteFunc(a.previewTabs, func(_ layout.RegionID, id layout.ViewID) bool { return id == v.ID })
	}
	return sessions
}

// shownTerminals counts the running sessions the views show.
func (a *app) shownTerminals(views []*layout.View) int {
	return len(slices.DeleteFunc(slices.Clone(views), func(v *layout.View) bool {
		session := a.sessionFor(v.ID)
		return session == nil || session.Exited()
	}))
}

func (a *app) confirmDeletePerspective(p *layout.Perspective) {
	count := a.shownTerminals(p.Views())
	if count == 0 {
		a.deletePerspective(p.ID)
		return
	}
	a.confirm(fmt.Sprintf(a.text("Delete perspective “%s”?", "删除视角「%s」？"), p.Name),
		fmt.Sprintf(a.text("Its terminals (%d) will be closed, together with any agents running in them.", "将关闭其中的 %d 个终端，其中运行的 agent 也会一起关掉。"), count),
		a.text("Delete", "删除"), func() { a.deletePerspective(p.ID) })
}

func (a *app) deletePerspective(id layout.PerspectiveID) {
	views, err := a.state.RemovePerspective(id)
	if err != nil {
		a.report(err)
		return
	}
	a.report(a.terminals.Close(a.dropViews(views)...))
	a.layoutChanged()
	a.focusCurrentPerspective()
}
