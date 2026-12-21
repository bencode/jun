package app

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/goals"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

// agentRowItem is one row in the Agents view: either a local terminal session
// (Session != nil) or a remote herdr agent (Remote != nil).
type agentRowItem struct {
	Session *terminal.Session
	Remote  *remote.Agent
}

// agentsViewState is what an Agents view keeps between frames.
type agentsViewState struct {
	room          ui.Rect        // the area under the counts, measured last frame
	idleOpen      bool           // the folded idle agents were shown
	starredOnly   bool           // showing only starred agents, flat in starred order
	followed      terminal.ID    // the current agent last scrolled to
	allScroll     ui.ScrollState // scroll position of the full list
	starredScroll ui.ScrollState // scroll position of the starred list
}

func (a *app) agentsState(view layout.ViewID) *agentsViewState {
	st := a.agentViews[view]
	if st == nil {
		st = &agentsViewState{}
		a.agentViews[view] = st
	}
	return st
}

func (a *app) agentsView(c *ui.Context, v *layout.View) {
	st := a.agentsState(v.ID)
	groups := a.agentDisplayGroups()
	items := slices.Concat(groups...)
	starred := a.starredItems(items)
	if len(starred) == 0 && st.starredOnly {
		st.starredOnly = false
		st.followed = a.lastTerminal
	}
	ui.Column(c.Key(v.ID)).Fill().Gap(8).Padding(12).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
			a.agentCounts(c, items, st, starred)
		})
		a.remoteStatusBar(c)
		if rs := a.roleRestore; rs != nil {
			ui.Text(c, a.roleRestoreStatus(rs)).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine()
		}
		if len(items) == 0 {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, a.text("No agents running", "没有正在运行的 agent")).Bold()
				ui.Text(c, a.text("Start claude, codex, pi or agy in a terminal to see it here.", "在终端里启动 claude、codex、pi 或 agy，就会显示在这里。")).
					TextColor(a.theme.TextMuted)
			})
			return
		}
		// The list fits its room, so the room is measured first.
		area := ui.Box(c).Grow(1).FillWidth().MinHeight(0)
		room := area.LayoutBounds()
		if room.W != st.room.W || room.H != st.room.H {
			st.room = room
			c.Invalidate()
		}
		visible := items
		if st.starredOnly {
			visible = starred
		}
		// A newly current agent is scrolled into view, once.
		follow := a.lastTerminal != 0 && st.followed != a.lastTerminal &&
			slices.ContainsFunc(visible, func(it agentRowItem) bool { return a.itemLocalID(it) == a.lastTerminal })
		if follow {
			st.followed = a.lastTerminal
		}
		area.Children(func() {
			if st.starredOnly {
				a.starredList(c, st, starred, room.H, follow)
			} else {
				a.agentList(c, st, groups, room.H, follow)
			}
		})
	})
}

func (a *app) agentDisplayGroups() [][]agentRowItem {
	localGroups := a.agentGroups()
	groups := make([][]agentRowItem, 0, len(localGroups))
	for _, g := range localGroups {
		rowGroup := make([]agentRowItem, len(g))
		for i, s := range g {
			rowGroup[i] = agentRowItem{Session: s}
		}
		groups = append(groups, rowGroup)
	}
	for _, m := range a.remoteSnap.Machines {
		if m.State != remote.StateConnected {
			continue
		}
		for _, ag := range m.Agents {
			copyAg := ag
			groups = append(groups, []agentRowItem{{Remote: &copyAg}})
		}
	}
	slices.SortStableFunc(groups, func(x, y []agentRowItem) int {
		if c := cmp.Compare(statusOrder[a.itemGroupUrgency(x)], statusOrder[a.itemGroupUrgency(y)]); c != 0 {
			return c
		}
		xr, yr := x[0].Remote != nil, y[0].Remote != nil
		if xr != yr {
			if xr {
				return 1
			}
			return -1
		}
		if xr {
			return cmp.Or(
				cmp.Compare(x[0].Remote.Machine, y[0].Remote.Machine),
				cmp.Compare(x[0].Remote.PaneID, y[0].Remote.PaneID),
			)
		}
		return 0
	})
	return groups
}

func (a *app) itemStatus(it agentRowItem) agent.Status {
	if it.Remote != nil {
		return it.Remote.Status
	}
	return a.agents[it.Session.ID].Status
}

func (a *app) itemLocalID(it agentRowItem) terminal.ID {
	if it.Remote != nil {
		id := a.remoteAttach[remoteKey{Machine: it.Remote.Machine, PaneID: it.Remote.PaneID}].LocalID
		if id != 0 && a.terminals.Get(id) != nil {
			return id
		}
		return 0
	}
	return it.Session.ID
}

func (a *app) itemGroupUrgency(group []agentRowItem) agent.Status {
	best := a.itemStatus(group[0])
	for _, it := range group[1:] {
		if st := a.itemStatus(it); statusOrder[st] < statusOrder[best] {
			best = st
		}
	}
	return best
}

// remoteStatusBar renders a single read-only line for remote machines that are
// connecting or offline; connected machines are omitted and the row takes no
// space when all configured remotes are connected.
func (a *app) remoteStatusBar(c *ui.Context) {
	var machines []remote.MachineSnapshot
	for _, m := range a.remoteSnap.Machines {
		if m.State != remote.StateConnected {
			machines = append(machines, m)
		}
	}
	if len(machines) == 0 {
		return
	}
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		for i, m := range machines {
			if i > 0 {
				ui.Text(c, "·").FontSize(theme.Caption).TextColor(a.theme.TextMuted)
			}
			var dot ui.Color
			var label string
			var tip string
			switch m.State {
			case remote.StateConnecting:
				dot = a.theme.TextMuted
				label = fmt.Sprintf("%s %s", m.Config.Name, a.text("connecting…", "连接中…"))
			default:
				dot = a.theme.Warning
				label = fmt.Sprintf("%s %s", m.Config.Name, a.text("offline", "离线"))
				tip = m.LastError
			}
			item := ui.Row(c.Key("remote-status-" + m.Config.Name)).Gap(5).AlignItems(ui.Center).Children(func() {
				box := ui.Box(c).Width(6).Height(6).Radius(3).Shrink(0)
				if m.State == remote.StateOffline {
					box.Border(1, dot)
				} else {
					box.Background(dot)
				}
				ui.Text(c, label).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine()
			})
			if tip != "" {
				item.Tooltip(tip)
			}
		}
	})
}

// memberIndent is how far an agent of a group is set in from its lead.
const memberIndent float32 = 18

// agentList lists the groups of agents under a heading for the status of
// their most urgent agent, in compact rows when rows would not fit, and
// with the idle ones folded under their heading when compact rows would
// not either. A heading counts the agents in its status, then all under it.
func (a *app) agentList(c *ui.Context, st *agentsViewState, groups [][]agentRowItem, height float32, follow bool) {
	var sections [][][]agentRowItem
	for i, group := range groups {
		if i == 0 || a.itemGroupUrgency(group) != a.itemGroupUrgency(groups[i-1]) {
			sections = append(sections, nil)
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], group)
	}
	compact, foldIdle := listFit(height, len(sections), len(slices.Concat(groups...)))
	ui.Scroll(c.Key("all-agents")).Fill().TrackScroll(&st.allScroll).Children(func() {
		ui.Column(c).FillWidth().Gap(rowGap).Children(func() {
			for _, section := range sections {
				status := a.itemGroupUrgency(section[0])
				heading := a.sectionHeading(slices.Concat(section...), status)
				if status == agent.Idle && foldIdle && !st.idleOpen {
					ui.ButtonBase(c).FillWidth().Height(groupHeight).Padding(0, 10).Radius(4).Justify(ui.Start).Children(func() {
						ui.Text(c, heading+" ▸").FontSize(theme.Caption).TextColor(a.theme.TextMuted)
					}).OnClick(func() { st.idleOpen = true })
					continue
				}
				ui.Row(c).FillWidth().Height(groupHeight).Padding(0, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, heading).FontSize(theme.Caption).TextColor(a.theme.TextMuted)
				})
				for _, group := range section {
					var groupLead terminal.ID
					if group[0].Session != nil {
						groupLead = group[0].Session.ID
					}
					for i, it := range group {
						row := a.groupRow(c, it, compact, groupLead, i, len(group))
						if follow && a.lastTerminal != 0 && a.itemLocalID(it) == a.lastTerminal {
							row.ScrollIntoView()
						}
					}
				}
			}
		})
	})
}

// starredList renders online starred agents flat in the order they were starred,
// never reordering on Working/Idle changes and never folding.
func (a *app) starredList(c *ui.Context, st *agentsViewState, starred []agentRowItem, height float32, follow bool) {
	compact, _ := listFit(height, 0, len(starred))
	ui.Scroll(c.Key("starred-agents")).Fill().TrackScroll(&st.starredScroll).Children(func() {
		ui.Column(c).FillWidth().Gap(rowGap).Children(func() {
			for _, it := range starred {
				var row ui.Element
				if it.Remote != nil {
					row = a.remoteAgentRow(c, *it.Remote, compact)
				} else {
					row = a.agentRow(c, it.Session, compact, 0)
				}
				if follow && a.lastTerminal != 0 && a.itemLocalID(it) == a.lastTerminal {
					row.ScrollIntoView()
				}
			}
		})
	})
}

// sectionHeading names the status of a section and counts its agents in
// that status, then, when others come with them in their groups, all.
func (a *app) sectionHeading(items []agentRowItem, status agent.Status) string {
	n := 0
	for _, it := range items {
		if a.itemStatus(it) == status {
			n++
		}
	}
	if n == len(items) {
		return fmt.Sprintf("%s %d", a.statusName(status), n)
	}
	return fmt.Sprintf("%s %d · %d", a.statusName(status), n, len(items))
}

// groupRow shows the agent at index i of its group: the lead as any row,
// the others set in under it, with a line from it.
func (a *app) groupRow(c *ui.Context, it agentRowItem, compact bool, groupLead terminal.ID, i, n int) ui.Element {
	if it.Remote != nil {
		return a.remoteAgentRow(c, *it.Remote, compact)
	}
	s := it.Session
	if i == 0 {
		return a.agentRow(c, s, compact, groupLead)
	}
	height := rowHeight
	if compact {
		height = compactRowHeight
	}
	// The line comes down through the gap above; the last row's ends at it.
	line := height + rowGap
	if i == n-1 {
		line = height/2 + rowGap
	}
	color := a.theme.TextMuted.Alpha(0.5)
	var row ui.Element
	ui.Row(c).FillWidth().Padding(0, 0, 0, memberIndent).Children(func() {
		ui.Box(c).Absolute().Left(8).Top(-rowGap).Width(1).Height(line).Background(color)
		ui.Box(c).Absolute().Left(8).Top(height / 2).Width(7).Height(1).Background(color)
		row = a.agentRow(c, s, compact, groupLead)
	})
	return row
}

func (a *app) agentCounts(c *ui.Context, items []agentRowItem, st *agentsViewState, starred []agentRowItem) {
	counts := map[agent.Status]int{}
	for _, it := range items {
		counts[a.itemStatus(it)]++
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		a.countChip(c, a.text("All", "全部"), len(items), nil)
		for _, status := range []agent.Status{agent.Waiting, agent.Working, agent.Idle} {
			color := a.statusColor(status)
			a.countChip(c, a.statusName(status), counts[status], &color)
		}
		if len(starred) > 0 {
			a.starFilterChip(c, st, len(starred))
			if st.starredOnly {
				a.starClearButton(c)
			}
		}
	})
}

func (a *app) starFilterChip(c *ui.Context, st *agentsViewState, n int) {
	pill := ui.ToggleBase(c.Key("star-filter"), &st.starredOnly).Height(24).Padding(0, 10).Gap(5).Radius(12).
		Label(fmt.Sprintf(a.text("Starred, %d", "星标，%d"), n)).
		Tooltip(a.text("Show starred agents only", "仅显示星标 agent")).
		Children(func() {
			ui.Text(c, "★").FontSize(theme.Caption).TextColor(a.theme.Warning)
			ui.Text(c, fmt.Sprintf("%d", n)).TextColor(a.theme.Text)
		})
	if st.starredOnly {
		pill.Background(a.theme.Warning.Alpha(0.16)).Border(1, a.theme.Warning)
	} else if pill.Hovered() {
		pill.Background(a.theme.SurfaceHover)
	} else {
		pill.Background(a.theme.Surface)
	}
	if pill.Changed() {
		st.followed = a.lastTerminal
	}
}

func (a *app) starClearButton(c *ui.Context) {
	text := a.text("Clear", "清空")
	btn := ui.ButtonBase(c.Key("star-clear")).Height(24).Padding(0, 6).Radius(6).
		Label(a.text("Clear Stars", "清空星标")).
		Tooltip(a.text("Clear starred agents", "清空星标"))
	color := a.theme.TextMuted
	if btn.Hovered() {
		color = a.theme.Text
	}
	btn.Children(func() {
		ui.Text(c, text).FontSize(theme.Caption).TextColor(color)
	}).OnClick(a.clearVisibleStars)
}

func (a *app) remoteAgentRow(c *ui.Context, ag remote.Agent, compact bool) ui.Element {
	key := remoteKey{Machine: ag.Machine, PaneID: ag.PaneID}
	starred := a.stars.has(remoteStarKey(ag))
	localID := a.itemLocalID(agentRowItem{Remote: &ag})
	height := rowHeight
	if compact {
		height = compactRowHeight
	}
	detail := remoteDetail(ag)
	tooltip := detail
	if ag.RawStatus == "unknown" {
		tooltip += " · status: unknown"
	}
	row := ui.ButtonBase(c.Key(key)).FillWidth().Height(height).Padding(0, 10).Gap(10).Radius(6).
		Label(a.remoteAgentLabel(ag, detail, starred)).Children(func() {
		if compact {
			a.remoteCompactHeading(c, ag, starred)
		} else {
			a.remoteFullHeading(c, ag, localID, detail, starred)
		}
		if localID != 0 && localID == a.lastTerminal {
			ui.Box(c).Absolute().Left(0).Top((height - 16) / 2).Width(2).Height(16).Radius(1).Background(a.theme.Accent)
		}
	})
	if compact || ag.RawStatus == "unknown" {
		row.Tooltip(tooltip)
	}
	if ag.Status == agent.Waiting {
		row.Background(a.statusColor(agent.Waiting).Alpha(0.14))
	} else if starred {
		row.Background(a.starTint())
	}
	if localID != 0 && localID == a.peek.id {
		row.Border(2, a.theme.Accent)
	}
	row.OnClick(func() {
		if row.ClickModifiers()&clickMod != 0 {
			a.revealRemote(key)
		} else {
			a.peekRemote(key)
		}
	}).ContextMenu(func(m *ui.Menu) { a.remoteAgentMenu(m, ag) })
	return row
}

func (a *app) remoteAgentLabel(ag remote.Agent, detail string, starred bool) string {
	label := fmt.Sprintf("%s, %s, %s", remoteDisplayName(ag), a.statusName(ag.Status), detail)
	if starred {
		label += a.text(", starred", "，已星标")
	}
	return label
}

func (a *app) remoteFullHeading(c *ui.Context, ag remote.Agent, localID terminal.ID, detail string, starred bool) {
	ui.Box(c).Width(8).Height(8).Radius(4).Shrink(0).Background(a.statusColor(ag.Status))
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			a.starMark(c, starred)
			a.mutedAgentIcon(c, ag.Kind, 13)
			if title := remoteRowTitle(ag); title != "" {
				ui.Text(c, remoteDisplayName(ag)).Bold().SingleLine().MinWidth(0).Ellipsis("…")
				ui.Text(c, title).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			} else {
				ui.Text(c, remoteDisplayName(ag)).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			}
		})
		ui.Text(c, detail).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine().Ellipsis("…")
	})
	if localID != 0 && localID == a.peek.id {
		ui.Text(c, a.text("Peeking", "查看中")).FontSize(theme.Caption).Shrink(0).TextColor(a.theme.Accent)
	}
	a.statusMark(c, ag.Status)
	a.machinePill(c, ag.Machine)
}

func (a *app) remoteCompactHeading(c *ui.Context, ag remote.Agent, starred bool) {
	ui.Box(c).Width(8).Height(8).Radius(4).Shrink(0).Background(a.statusColor(ag.Status))
	a.compactAgentIcon(c, ag.Kind, starred)
	if title := remoteRowTitle(ag); title != "" {
		ui.Text(c, remoteDisplayName(ag)).Bold().SingleLine().MinWidth(0).Ellipsis("…")
		ui.Text(c, title).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
	} else {
		ui.Text(c, remoteDisplayName(ag)).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
	}
	a.statusMark(c, ag.Status)
	a.machinePill(c, ag.Machine)
}

func (a *app) machinePill(c *ui.Context, machine string) {
	ui.Box(c).Height(18).Padding(0, 6).Radius(4).Shrink(0).Border(1, a.theme.Border).Center().Children(func() {
		ui.Text(c, machine).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine()
	})
}

// countChip shows a count as a pill, led by the color of its status; a
// count of none is muted.
func (a *app) countChip(c *ui.Context, name string, n int, dot *ui.Color) {
	text := a.theme.Text
	if n == 0 {
		text = a.theme.TextMuted
	}
	ui.Row(c).Height(24).Padding(0, 10).Gap(6).Radius(12).AlignItems(ui.Center).Background(a.theme.Surface).Children(func() {
		if dot != nil {
			color := *dot
			if n == 0 {
				color = a.theme.TextMuted
			}
			ui.Box(c).Width(6).Height(6).Radius(3).Shrink(0).Background(color)
		}
		ui.Text(c, fmt.Sprintf("%s %d", name, n)).TextColor(text)
	})
}

// agentRow shows an agent in a list: its title over its project and kind,
// or, compact, its title beside its project's tile. The current agent is
// marked as the rail marks the current project. It marks the agent's lead
// unless that is its group's, whose line marks it.
func (a *app) agentRow(c *ui.Context, s *terminal.Session, compact bool, groupLead terminal.ID) ui.Element {
	info := a.agents[s.ID]
	starred := a.stars.has(localStarKey(s.ID))
	height, content := rowHeight, func() { a.agentHeading(c, s, info, groupLead, starred) }
	if compact {
		height, content = compactRowHeight, func() { a.compactHeading(c, s, info, groupLead, starred) }
	}
	row := ui.ButtonBase(c.Key(s.ID)).FillWidth().Height(height).Padding(0, 10).Gap(10).Radius(6).
		Label(a.agentLabel(s)).Children(func() {
		content()
		if s.ID == a.lastTerminal {
			ui.Box(c).Absolute().Left(0).Top((height - 16) / 2).Width(2).Height(16).Radius(1).Background(a.theme.Accent)
		}
	})
	if compact {
		row.Tooltip(agentDetail(s, info))
	}
	if info.Status == agent.Waiting {
		row.Background(a.statusColor(agent.Waiting).Alpha(0.14))
	} else if a.taskOwnerChosen(s.ID) {
		row.Background(a.taskTint())
	} else if starred {
		row.Background(a.starTint())
	}
	if s.ID == a.peek.id {
		row.Border(2, a.theme.Accent)
	}
	row.OnClick(a.agentClick(row, s.ID)).ContextMenu(func(m *ui.Menu) { a.agentMenu(m, s) })
	return row
}

func (a *app) compactAgentIcon(c *ui.Context, kind agent.Kind, starred bool) {
	if !starred {
		a.mutedAgentIcon(c, kind, 13)
		return
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
		a.starMark(c, true)
		a.mutedAgentIcon(c, kind, 13)
	})
}

func (a *app) compactHeading(c *ui.Context, s *terminal.Session, info agentInfo, groupLead terminal.ID, starred bool) {
	ui.Box(c).Width(8).Height(8).Radius(4).Shrink(0).Background(a.statusColor(info.Status))
	a.compactAgentIcon(c, info.Kind, starred)
	a.terminalName(c, s)
	ui.Text(c, a.rowTitle(s)).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
	a.leadMark(c, s, groupLead)
	a.timerMark(c, s)
	a.heldMark(c, s)
	a.statusMark(c, info.Status)
	ui.Box(c).Width(22).Height(16).Radius(4).Shrink(0).Background(projectColor(s.ProjectName)).Center().Children(func() {
		ui.Text(c, projectAbbrev(s.ProjectName)).FontSize(theme.Caption).Bold().TextColor(ui.RGB(255, 255, 255))
	})
}

// agentClick peeks the agent, or closes the drawer peeking it; with ⌘
// held, it shows its tab.
func (a *app) agentClick(e ui.Element, id terminal.ID) func() {
	return func() { a.clickAgent(id, e.ClickModifiers()&clickMod != 0) }
}

// clickAgent peeks the agent, or closes its peek; with reveal, it shows the
// agent's terminal in its tab.
func (a *app) clickAgent(id terminal.ID, reveal bool) {
	if reveal {
		a.revealSession(id)
	} else if id == a.peek.id {
		a.closePeek()
	} else {
		a.peekAgent(id)
	}
}

func (a *app) agentHeading(c *ui.Context, s *terminal.Session, info agentInfo, groupLead terminal.ID, starred bool) {
	ui.Box(c).Width(8).Height(8).Radius(4).Shrink(0).Background(a.statusColor(info.Status))
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			a.starMark(c, starred)
			a.mutedAgentIcon(c, info.Kind, 13)
			a.terminalName(c, s)
			ui.Text(c, a.rowTitle(s)).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		})
		ui.Text(c, agentDetail(s, info)).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine().Ellipsis("…")
	})
	if s.ID == a.peek.id {
		ui.Text(c, a.text("Peeking", "查看中")).FontSize(theme.Caption).Shrink(0).TextColor(a.theme.Accent)
	}
	a.leadMark(c, s, groupLead)
	a.timerMark(c, s)
	a.heldMark(c, s)
	a.statusMark(c, info.Status)
}

// statusMark names the status, except Idle: the dot tells it, and most
// agents are idle.
func (a *app) statusMark(c *ui.Context, status agent.Status) {
	if status != agent.Idle {
		ui.Text(c, a.statusName(status)).FontSize(theme.Caption).Shrink(0).TextColor(a.statusColor(status))
	}
}

// agentDetail is what a row leaves out to keep short: the terminal's
// number, its project and the agent's kind.
func agentDetail(s *terminal.Session, info agentInfo) string {
	return fmt.Sprintf("#%d · %s · %s", s.ID, s.ProjectName, agentName(info.Kind))
}

// terminalName shows the name agents call the terminal by, else, for an
// agent not named yet, the terminal's number.
func (a *app) terminalName(c *ui.Context, s *terminal.Session) {
	if name := a.names[s.ID]; name != "" {
		ui.Text(c, name).Bold().SingleLine().Shrink(0)
	} else {
		a.terminalNumber(c, s)
	}
}

// leadMark names the agent that leads the agent, if one does other than
// its group's lead: by its name, else its terminal's number.
func (a *app) leadMark(c *ui.Context, s *terminal.Session, groupLead terminal.ID) {
	if lead := a.lead(s.ID); lead != 0 && lead != groupLead {
		mark := cmp.Or(a.names[lead], fmt.Sprintf("#%d", lead))
		ui.Text(c, "↳ "+mark).FontSize(theme.Caption).Shrink(0).TextColor(a.theme.TextMuted)
	}
}

// timerMark shows the agent's timer, if it has one: its interval and when
// it fires next, or for one that fires once, when.
func (a *app) timerMark(c *ui.Context, s *terminal.Session) {
	if text := a.timerText(s.ID); text != "" {
		ui.Text(c, "⏱ "+text).FontSize(theme.Caption).Shrink(0).TextColor(a.theme.TextMuted)
	}
}

// heldMark counts the texts held for the agent until the user's draft goes.
func (a *app) heldMark(c *ui.Context, s *terminal.Session) {
	if n := len(a.heldSends[s.ID]); n > 0 {
		ui.Text(c, fmt.Sprintf("✉ %d", n)).FontSize(theme.Caption).Shrink(0).TextColor(a.theme.TextMuted)
	}
}

func (a *app) timerText(id terminal.ID) string {
	t, ok := a.timers[id]
	if !ok {
		return ""
	}
	if t.every == 0 {
		return timerLabel(t)
	}
	return timerLabel(t) + " · " + t.next.Format("15:04")
}

func (a *app) agentTitle(s *terminal.Session) string {
	if title := agent.DisplayTitle(s.Terminal.Title()); title != "" {
		return title
	}
	return a.sessionTitle(s)
}

// rowTitle is what an agent's row says it works on: the task it does, with
// how many more it does, else nothing. An agent's own title is not shown:
// it names how its conversation began, not what it does now.
func (a *app) rowTitle(s *terminal.Session) string {
	t, more, ok := a.ownerTask(a.names[s.ID])
	if !ok {
		return ""
	}
	title := taskNumber(t.ID) + " " + t.Title
	if more > 0 {
		title += fmt.Sprintf(" +%d", more)
	}
	return title
}

// ownerTask is the task the named role does, the most urgent and of those
// the latest started, with how many more it does.
func (a *app) ownerTask(name string) (goals.Task, int, bool) {
	if name == "" {
		return goals.Task{}, 0, false
	}
	doing := goals.SelectTasks(a.goals, goals.TaskFilter{States: []goals.TaskState{goals.TaskDoing}, Owner: name})
	if len(doing) == 0 {
		return goals.Task{}, 0, false
	}
	started := func(t goals.Task) time.Time { return *cmp.Or(t.Started, &t.Created) }
	t := slices.MinFunc(doing, func(x, y goals.Task) int {
		return cmp.Or(cmp.Compare(slices.Index(goals.Priorities, x.Priority), slices.Index(goals.Priorities, y.Priority)),
			started(y).Compare(started(x)))
	})
	return t, len(doing) - 1, true
}

func (a *app) agentLabel(s *terminal.Session) string {
	info := a.agents[s.ID]
	label := fmt.Sprintf("%s, %s %s", a.statusName(info.Status), s.ProjectName, agentName(info.Kind))
	if title := a.rowTitle(s); title != "" {
		label = title + ", " + label
	}
	label = cmp.Or(a.names[s.ID], fmt.Sprintf("#%d", s.ID)) + ", " + label
	if lead := a.lead(s.ID); lead != 0 {
		label += fmt.Sprintf(a.text(", led by #%d", "，协调者 #%d"), lead)
	}
	if timer := a.timerText(s.ID); timer != "" {
		label += a.text(", timer ", "，定时 ") + timer
	}
	if n := len(a.heldSends[s.ID]); n > 0 {
		label += fmt.Sprintf(a.text(", %d waiting to send", "，%d 条待发"), n)
	}
	if a.stars.has(localStarKey(s.ID)) {
		label += a.text(", starred", "，已星标")
	}
	if s.ID == a.lastTerminal {
		label += a.text(", current", "，当前")
	}
	return label
}

func agentName(kind agent.Kind) string {
	return map[agent.Kind]string{agent.Claude: "Claude", agent.Codex: "Codex", agent.Pi: "Pi", agent.Agy: "Agy"}[kind]
}

func (a *app) statusName(status agent.Status) string {
	names := map[agent.Status][2]string{agent.Waiting: {"Waiting", "等待中"}, agent.Working: {"Working", "工作中"}, agent.Idle: {"Idle", "空闲"}}
	pair := names[status]
	return a.text(pair[0], pair[1])
}

func (a *app) statusColor(status agent.Status) ui.Color {
	return map[agent.Status]ui.Color{agent.Waiting: a.theme.Warning, agent.Working: a.theme.Accent, agent.Idle: a.theme.TextMuted}[status]
}
