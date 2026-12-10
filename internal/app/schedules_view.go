package app

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

// loopState is the latest status a running loop's shell script wrote to its
// runtime status file.
type loopState struct {
	running   bool
	startedAt time.Time
	endedAt   time.Time
	hasExit   bool
	exitCode  int
}

// parseLoopState parses a single status line written by loopProgram:
// "<running|done> <startUnix> <endUnix> <exitCode>".
func parseLoopState(data []byte) (loopState, bool) {
	fields := strings.Fields(string(data))
	if len(fields) != 4 {
		return loopState{}, false
	}
	kind := fields[0]
	if kind != "running" && kind != "done" {
		return loopState{}, false
	}
	startSec, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || startSec <= 0 {
		return loopState{}, false
	}
	endSec, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || endSec < 0 {
		return loopState{}, false
	}
	code, err := strconv.Atoi(fields[3])
	if err != nil || code < -1 {
		return loopState{}, false
	}
	hasExit := endSec > 0 && code >= 0
	if kind == "done" && !hasExit {
		return loopState{}, false
	}
	st := loopState{
		running:   kind == "running",
		startedAt: time.Unix(startSec, 0),
		hasExit:   hasExit,
		exitCode:  code,
	}
	if endSec > 0 {
		st.endedAt = time.Unix(endSec, 0)
	}
	return st, true
}

// readLoopStates reads each live loop's runtime status file off the UI thread.
func readLoopStates(files map[terminal.ID]string) map[terminal.ID]loopState {
	states := make(map[terminal.ID]loopState, len(files))
	for id, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				log.Printf("Jun: read loop status %q: %v", path, err)
			}
			continue
		}
		if st, ok := parseLoopState(data); ok {
			states[id] = st
		}
	}
	return states
}

type scheduleKind uint8

const (
	scheduleLoop scheduleKind = iota + 1
	scheduleTimer
)

// scheduleKey identifies a row of the Schedules list across redraws.
type scheduleKey struct {
	kind     scheduleKind
	terminal terminal.ID
}

// scheduleRow is either a section heading or one loop or terminal timer.
type scheduleRow struct {
	heading  string
	kind     scheduleKind
	terminal terminal.ID
	name     string // terminal/role name for timers; "" if unnamed
	project  string
	dir      string
	cadence  string // interval ("1m", "30m") or one-shot clock ("15:04")
	command  string // loop command
	text     string // timer prompt
	running  bool
	lastAt   time.Time
	hasExit  bool
	exitCode int
	nextAt   time.Time
}

func (r scheduleRow) key() scheduleKey {
	return scheduleKey{kind: r.kind, terminal: r.terminal}
}

func (r scheduleRow) failed() bool {
	return r.kind == scheduleLoop && r.hasExit && r.exitCode != 0
}

// scheduleRows builds the Schedules list: live loops (failed first, then by
// project order and ID), followed by active terminal timers (soonest next fire
// first, then by ID).
func (a *app) scheduleRows(now time.Time) []scheduleRow {
	projectOrder := func(name string) int {
		i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return p.Name == name })
		if i < 0 {
			return len(a.state.Projects)
		}
		return i
	}

	var loops []scheduleRow
	for id, l := range a.loops {
		s := a.terminals.Get(id)
		if s == nil || s.Exited() {
			continue
		}
		st := a.loopStates[id]
		row := scheduleRow{
			kind:     scheduleLoop,
			terminal: id,
			project:  cmp.Or(l.project, s.ProjectName),
			dir:      l.dir,
			cadence:  everyLabel(l.every),
			command:  l.command,
			running:  st.running,
			hasExit:  st.hasExit,
			exitCode: st.exitCode,
		}
		if st.hasExit {
			row.lastAt = st.endedAt
			if !st.running {
				row.nextAt = st.endedAt.Add(l.every)
			}
		} else if st.running {
			row.lastAt = st.startedAt
		}
		loops = append(loops, row)
	}
	slices.SortFunc(loops, func(x, y scheduleRow) int {
		xf, yf := 1, 1
		if x.failed() {
			xf = 0
		}
		if y.failed() {
			yf = 0
		}
		return cmp.Or(
			cmp.Compare(xf, yf),
			cmp.Compare(projectOrder(x.project), projectOrder(y.project)),
			cmp.Compare(x.terminal, y.terminal),
		)
	})

	var timers []scheduleRow
	for id, t := range a.timers {
		s := a.terminals.Get(id)
		if s == nil || s.Exited() {
			continue
		}
		cadence := scheduleClock(t.next, now)
		if t.every != 0 {
			cadence = everyLabel(t.every)
		}
		timers = append(timers, scheduleRow{
			kind:     scheduleTimer,
			terminal: id,
			name:     a.names[id],
			project:  s.ProjectName,
			cadence:  cadence,
			text:     t.text,
			lastAt:   t.lastFired,
			nextAt:   t.next,
		})
	}
	slices.SortFunc(timers, func(x, y scheduleRow) int {
		return cmp.Or(x.nextAt.Compare(y.nextAt), cmp.Compare(x.terminal, y.terminal))
	})

	var rows []scheduleRow
	if len(loops) > 0 {
		rows = append(rows, scheduleRow{heading: fmt.Sprintf(a.text("Loops %d", "Loop %d"), len(loops))})
		rows = append(rows, loops...)
	}
	if len(timers) > 0 {
		rows = append(rows, scheduleRow{heading: fmt.Sprintf(a.text("Timers %d", "定时器 %d"), len(timers))})
		rows = append(rows, timers...)
	}
	return rows
}

// schedulesView lists every running loop and active terminal timer in Global.
// Like Tasks and Messages, it only reads them; clicking peeks the terminal
// (⌘-click opens its tab).
func (a *app) schedulesView(c *ui.Context) {
	c.After(time.Minute) // keep clock labels fresh when nothing else invalidates
	now := time.Now()
	rows := a.scheduleRows(now)
	ui.Column(c.Key("schedules")).Fill().Children(func() {
		if len(rows) == 0 {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Padding(12).Gap(4).Children(func() {
				ui.Text(c, a.text("No loops or timers.", "没有 loop 或定时器。")).Bold()
				ui.Text(c, a.text("Start one with jun tool loop or jun tool terminals update --every / --at.",
					"用 jun tool loop 或 jun tool terminals update --every / --at 创建。")).TextColor(a.theme.TextMuted)
			})
			return
		}
		a.scheduleList(c, rows, now)
	})
}

func (a *app) scheduleList(c *ui.Context, rows []scheduleRow, now time.Time) {
	selected := -1
	if a.scheduleSelected.terminal != 0 {
		selected = slices.IndexFunc(rows, func(r scheduleRow) bool {
			return r.heading == "" && r.key() == a.scheduleSelected
		})
	}
	st := &a.schedulesList
	st.Selected = &selected
	st.Choose(selected)
	st.Header = func(i int) bool { return rows[i].heading != "" }
	st.Key = func(i int) any {
		if rows[i].heading != "" {
			return "heading:" + rows[i].heading
		}
		return rows[i].key()
	}
	st.Label = func(i int) string { return a.scheduleRowLabel(rows[i]) }

	clicked := false
	list := ui.List(c, st, len(rows), func(i int) {
		r := rows[i]
		if r.heading != "" {
			ui.Row(c).FillWidth().Height(groupHeight).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, r.heading).FontSize(theme.Caption).TextColor(a.theme.TextMuted)
			})
			return
		}
		if a.scheduleRowView(c, r, now, i == selected) {
			selected, clicked = i, true
		}
	}).Gap(4).Grow(1).FillWidth().Padding(4, 6, 8, 6)
	if clicked {
		list.Focus()
		c.Invalidate()
	}
	a.scheduleSelected = scheduleKey{}
	if selected >= 0 && selected < len(rows) && rows[selected].heading == "" {
		a.scheduleSelected = rows[selected].key()
		if list.Submitted() {
			a.openSchedule(rows[selected], false)
			c.Invalidate()
		}
	}
}

func (a *app) scheduleRowView(c *ui.Context, r scheduleRow, now time.Time, chosen bool) bool {
	border := ui.Transparent // always present so peeking moves no row
	if r.terminal == a.peek.id {
		border = a.theme.Accent
	}
	row := ui.Column(c).FillWidth().Gap(3).Padding(6, 8).Radius(6).Border(messageBorder, border)
	if r.failed() && !chosen {
		row.Background(a.theme.Danger.Alpha(0.10))
	}
	row.Tooltip(a.scheduleTooltip(r))

	size := a.messageSize()
	muted := a.messageMuted(chosen)
	dot := a.scheduleDotColor(r, now, chosen)

	row.Children(func() {
		// Line 1: status dot, type pill, cadence, #id, command or "role: text".
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(4).Shrink(0).Background(dot)
			a.scheduleBadge(c, a.scheduleKindLabel(r.kind))
			ui.Text(c, r.cadence).FontSize(theme.Caption).Bold().TextColor(muted).Shrink(0).SingleLine()
			ui.Text(c, fmt.Sprintf("#%d", r.terminal)).FontSize(theme.Caption).TextColor(muted).Shrink(0).SingleLine()
			if r.kind == scheduleLoop {
				ui.Text(c, r.command).FontSize(size).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			} else {
				a.scheduleTimerTitle(c, r, size, muted)
			}
		})
		// Line 2: project, last run / exit code (red if non-zero), next time.
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Padding(0, 0, 0, 14).Children(func() {
			if r.project != "" {
				ui.Text(c, r.project).FontSize(theme.Caption).TextColor(muted).Shrink(0).SingleLine()
				ui.Text(c, "·").FontSize(theme.Caption).TextColor(muted).Shrink(0)
			}
			if r.kind == scheduleLoop {
				a.scheduleLoopMeta(c, r, now, chosen, muted)
			} else {
				a.scheduleTimerMeta(c, r, now, muted)
			}
		})
	})

	if row.Clicked() {
		a.openSchedule(r, row.ClickModifiers()&clickMod != 0)
		return true
	}
	return false
}

func (a *app) scheduleBadge(c *ui.Context, label string) {
	ui.Box(c).Shrink(0).Padding(1, 5).Radius(4).Background(a.theme.Surface).Children(func() {
		ui.Text(c, label).FontSize(theme.Caption).TextColor(a.theme.TextMuted).SingleLine()
	})
}

func (a *app) scheduleTimerTitle(c *ui.Context, r scheduleRow, size float32, muted ui.Color) {
	if r.name == "" && r.text == "" {
		ui.Text(c, a.text("(no text)", "（无提示词）")).FontSize(size).TextColor(muted).Grow(1).MinWidth(0).SingleLine()
		return
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(0).AlignItems(ui.Center).Children(func() {
		if r.name != "" {
			ui.Text(c, r.name).FontSize(size).Bold().Shrink(0).SingleLine()
		}
		if r.text != "" {
			text := r.text
			if r.name != "" {
				text = a.text(": ", "：") + r.text
			}
			ui.Text(c, text).FontSize(size).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		}
	})
}

func (a *app) scheduleLoopMeta(c *ui.Context, r scheduleRow, now time.Time, chosen bool, muted ui.Color) {
	accent := a.theme.Accent
	if chosen {
		accent = a.theme.AccentText
	}
	switch {
	case r.running && !r.hasExit:
		text := a.text("Running", "运行中")
		if !r.lastAt.IsZero() {
			text += " · " + scheduleClock(r.lastAt, now)
		}
		ui.Text(c, text).FontSize(theme.Caption).TextColor(accent).MinWidth(0).SingleLine().Ellipsis("…")
	case r.running && r.hasExit:
		ui.Text(c, a.text("Running", "运行中")).FontSize(theme.Caption).TextColor(accent).Shrink(0).SingleLine()
		ui.Text(c, "·").FontSize(theme.Caption).TextColor(muted).Shrink(0)
		ui.Text(c, a.text("last", "上次")).FontSize(theme.Caption).TextColor(muted).Shrink(0).SingleLine()
		a.scheduleExitBadge(c, r.exitCode, chosen, muted)
	case r.hasExit:
		ui.Text(c, fmt.Sprintf(a.text("Last %s", "上次 %s"), scheduleClock(r.lastAt, now))).
			FontSize(theme.Caption).TextColor(muted).Shrink(0).SingleLine()
		ui.Text(c, "·").FontSize(theme.Caption).TextColor(muted).Shrink(0)
		a.scheduleExitBadge(c, r.exitCode, chosen, muted)
		if !r.nextAt.IsZero() {
			ui.Text(c, "·").FontSize(theme.Caption).TextColor(muted).Shrink(0)
			next := scheduleClock(r.nextAt, now)
			if !r.nextAt.After(now) {
				next = a.text("soon", "即将")
			}
			ui.Text(c, fmt.Sprintf(a.text("Next %s", "下次 %s"), next)).
				FontSize(theme.Caption).TextColor(muted).MinWidth(0).SingleLine().Ellipsis("…")
		}
	default:
		ui.Text(c, a.text("Starting", "启动中")).FontSize(theme.Caption).TextColor(muted).SingleLine()
	}
}

func (a *app) scheduleExitBadge(c *ui.Context, code int, chosen bool, muted ui.Color) {
	label := fmt.Sprintf("exit %d", code)
	if code == 0 {
		ui.Text(c, label).FontSize(theme.Caption).TextColor(muted).Shrink(0).SingleLine()
		return
	}
	if chosen {
		ui.Box(c).Shrink(0).Padding(0, 5).Radius(4).Background(a.theme.Surface).Children(func() {
			ui.Text(c, label).FontSize(theme.Caption).Bold().TextColor(a.theme.Danger).SingleLine()
		})
		return
	}
	ui.Text(c, label).FontSize(theme.Caption).Bold().TextColor(a.theme.Danger).Shrink(0).SingleLine()
}

func (a *app) scheduleTimerMeta(c *ui.Context, r scheduleRow, now time.Time, muted ui.Color) {
	last := a.text("Not fired yet", "尚未触发")
	if !r.lastAt.IsZero() {
		last = fmt.Sprintf(a.text("Last %s", "上次 %s"), scheduleClock(r.lastAt, now))
	}
	next := a.text("When idle", "待空闲")
	if r.nextAt.After(now) {
		next = fmt.Sprintf(a.text("Next %s", "下次 %s"), scheduleClock(r.nextAt, now))
	}
	ui.Text(c, last+" · "+next).FontSize(theme.Caption).TextColor(muted).MinWidth(0).SingleLine().Ellipsis("…")
}

func (a *app) openSchedule(r scheduleRow, reveal bool) {
	if r.terminal == 0 {
		return
	}
	if r.kind == scheduleTimer {
		if _, isAgent := a.agents[r.terminal]; !isAgent {
			a.revealSession(r.terminal)
			return
		}
	}
	a.clickAgent(r.terminal, reveal)
}

func (a *app) loopStatusColor(st loopState) ui.Color {
	if st.hasExit && st.exitCode != 0 {
		return a.theme.Danger
	}
	if st.running {
		return a.theme.Accent
	}
	if st.hasExit {
		return a.theme.Success
	}
	return a.theme.TextMuted
}

func (a *app) scheduleDotColor(r scheduleRow, now time.Time, chosen bool) ui.Color {
	color := a.theme.Accent
	if r.kind == scheduleLoop {
		color = a.loopStatusColor(loopState{running: r.running, hasExit: r.hasExit, exitCode: r.exitCode})
	} else if !r.nextAt.IsZero() && !r.nextAt.After(now) {
		color = a.theme.Warning
	}
	if chosen && color == a.theme.Accent {
		return a.theme.AccentText
	}
	return color
}

func (a *app) scheduleKindLabel(kind scheduleKind) string {
	if kind == scheduleLoop {
		return "Loop"
	}
	return a.text("Timer", "定时")
}

func (a *app) scheduleTooltip(r scheduleRow) string {
	if r.kind == scheduleLoop {
		if r.dir != "" {
			return r.command + "\n" + r.dir
		}
		return r.command
	}
	if r.name != "" && r.text != "" {
		return r.name + a.text(": ", "：") + r.text
	}
	return cmp.Or(r.text, r.name, fmt.Sprintf("#%d", r.terminal))
}

func (a *app) scheduleRowLabel(r scheduleRow) string {
	if r.heading != "" {
		return r.heading
	}
	if r.kind == scheduleLoop {
		label := fmt.Sprintf("Loop %s #%d %s", r.cadence, r.terminal, r.command)
		if r.hasExit {
			label += fmt.Sprintf(", exit %d", r.exitCode)
		}
		return label
	}
	who := cmp.Or(r.name, fmt.Sprintf("#%d", r.terminal))
	if r.text != "" {
		return fmt.Sprintf("%s %s %s: %s", a.scheduleKindLabel(r.kind), r.cadence, who, r.text)
	}
	return fmt.Sprintf("%s %s %s", a.scheduleKindLabel(r.kind), r.cadence, who)
}

// scheduleClock formats a local timestamp as HH:MM when on the same calendar
// day as now, else MM-DD HH:MM.
func scheduleClock(t, now time.Time) string {
	tl, nl := t.Local(), now.Local()
	if tl.Year() == nl.Year() && tl.YearDay() == nl.YearDay() {
		return tl.Format("15:04")
	}
	return tl.Format("01-02 15:04")
}
