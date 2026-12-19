package app

import (
	"slices"

	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

// starKey uniquely identifies one running agent in this Jun session.
// Exactly one of Local != 0 or Remote.Machine != "" holds.
type starKey struct {
	Local  terminal.ID
	Remote remoteKey
}

type starEntry struct {
	Key        starKey
	TerminalID string // remote herdr terminal_id snapshot; empty for local
}

// agentStars holds the user's in-memory starred agents in the order they were
// starred. Stars live only for the current Jun run.
type agentStars struct {
	entries []starEntry
}

func localStarKey(id terminal.ID) starKey { return starKey{Local: id} }

func remoteStarKey(ag remote.Agent) starKey {
	return starKey{Remote: remoteKey{Machine: ag.Machine, PaneID: ag.PaneID}}
}

func itemStarKey(it agentRowItem) starKey {
	if it.Remote != nil {
		return remoteStarKey(*it.Remote)
	}
	return localStarKey(it.Session.ID)
}

func (s *agentStars) has(k starKey) bool {
	return slices.ContainsFunc(s.entries, func(e starEntry) bool { return e.Key == k })
}

func (s *agentStars) toggle(k starKey, remoteTID string) bool {
	if i := slices.IndexFunc(s.entries, func(e starEntry) bool { return e.Key == k }); i >= 0 {
		s.entries = slices.Delete(s.entries, i, i+1)
		return false
	}
	s.entries = append(s.entries, starEntry{Key: k, TerminalID: remoteTID})
	return true
}

func (s *agentStars) clear(keys []starKey) {
	if len(keys) == 0 || len(s.entries) == 0 {
		return
	}
	drop := make(map[starKey]bool, len(keys))
	for _, k := range keys {
		drop[k] = true
	}
	s.entries = slices.DeleteFunc(s.entries, func(e starEntry) bool { return drop[e.Key] })
}

func (s *agentStars) pruneLocal(closed []terminal.ID) {
	if len(closed) == 0 || len(s.entries) == 0 {
		return
	}
	s.entries = slices.DeleteFunc(s.entries, func(e starEntry) bool {
		return e.Key.Local != 0 && slices.Contains(closed, e.Key.Local)
	})
}

func (s *agentStars) pruneLocalLive(agents map[terminal.ID]agentInfo) {
	if len(s.entries) == 0 {
		return
	}
	s.entries = slices.DeleteFunc(s.entries, func(e starEntry) bool {
		if e.Key.Local == 0 {
			return false
		}
		_, ok := agents[e.Key.Local]
		return !ok
	})
}

func (s *agentStars) pruneRemote(snap remote.Snapshot) {
	if len(s.entries) == 0 {
		return
	}
	connected := make(map[string]bool, len(snap.Machines))
	live := map[remoteKey]remote.Agent{}
	for _, m := range snap.Machines {
		if m.State != remote.StateConnected {
			continue
		}
		connected[m.Config.Name] = true
		for _, ag := range m.Agents {
			live[remoteKey{Machine: ag.Machine, PaneID: ag.PaneID}] = ag
		}
	}
	s.entries = slices.DeleteFunc(s.entries, func(e starEntry) bool {
		if e.Key.Remote.Machine == "" || !connected[e.Key.Remote.Machine] {
			return false
		}
		ag, ok := live[e.Key.Remote]
		if !ok {
			return true
		}
		return e.TerminalID != "" && ag.TerminalID != e.TerminalID
	})
}

// starredItems picks currently online starred items in the order they were starred.
func (a *app) starredItems(items []agentRowItem) []agentRowItem {
	if len(a.stars.entries) == 0 || len(items) == 0 {
		return nil
	}
	byKey := make(map[starKey]agentRowItem, len(items))
	for _, it := range items {
		byKey[itemStarKey(it)] = it
	}
	var out []agentRowItem
	for _, e := range a.stars.entries {
		if it, ok := byKey[e.Key]; ok {
			out = append(out, it)
		}
	}
	return out
}

func (a *app) onlineStarKeys() []starKey {
	items := slices.Concat(a.agentDisplayGroups()...)
	keys := make([]starKey, len(items))
	for i, it := range items {
		keys[i] = itemStarKey(it)
	}
	return keys
}

func (a *app) hasVisibleStars() bool {
	if len(a.stars.entries) == 0 {
		return false
	}
	for _, k := range a.onlineStarKeys() {
		if a.stars.has(k) {
			return true
		}
	}
	return false
}

// clearVisibleStars clears all currently online starred agents (leaving stars
// on temporarily offline remote machines intact) and exits starred-only mode
// across all Agents views.
func (a *app) clearVisibleStars() {
	a.stars.clear(a.onlineStarKeys())
	for _, st := range a.agentViews {
		st.starredOnly = false
		st.followed = 0
	}
}

func (a *app) starTint() ui.Color { return a.theme.Warning.Alpha(0.08) }

func (a *app) starMark(c *ui.Context, starred bool) {
	if starred {
		ui.Text(c, "★").FontSize(theme.Caption).TextColor(a.theme.Warning).Shrink(0)
	}
}

func (a *app) starMenuItems(m *ui.Menu, key starKey, remoteTID string) {
	label := a.text("Star", "星标")
	if a.stars.has(key) {
		label = a.text("Unstar", "取消星标")
	}
	if m.Item(label).ID("star").Chosen() {
		a.stars.toggle(key, remoteTID)
	}
	if a.hasVisibleStars() && m.Item(a.text("Clear Stars", "清空星标")).ID("clear-stars").Chosen() {
		a.clearVisibleStars()
	}
}

func (a *app) agentMenu(m *ui.Menu, s *terminal.Session) {
	a.starMenuItems(m, localStarKey(s.ID), "")
	if project := a.state.CurrentProject(); project != nil && s.ProjectName == project.Name {
		m.Separator()
		a.reviewChangesItem(m, s, project)
	}
}

func (a *app) remoteAgentMenu(m *ui.Menu, ag remote.Agent) {
	a.starMenuItems(m, remoteStarKey(ag), ag.TerminalID)
}
