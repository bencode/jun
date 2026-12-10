package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// agentTimer is when Jun next signals the agent in a terminal: every
// interval from its anchor slot, or once for none.
type agentTimer struct {
	every     time.Duration
	from      time.Time
	next      time.Time
	text      string
	lastFired time.Time // when this timer last sent its signal in this run; zero before first fire
}

// toolUpdateTerminal names the terminal, or drops its name for none, sets
// or drops its timer, and sets or drops its lead. It checks all first, to
// change nothing when it refuses any. A name is no other running
// terminal's, whatever its case: agents find a terminal by it. An agent
// naming its own terminal gives the role of the name its session, or takes
// it out of its role for none. A role's name given otherwise, as to bring
// the role back in the terminal its session resumed in, opens the role and
// gives the terminal the role's lead, when it runs, else none.
func (a *app) toolUpdateTerminal(req tool.Request, callers []int) error {
	s, err := a.toolTerminal(req.Terminal)
	if err != nil {
		return err
	}
	var own roles.Session
	var hasOwn, adopt bool
	if req.Name != nil {
		if err := a.checkTerminalName(s, *req.Name); err != nil {
			return err
		}
		if own, hasOwn, err = a.ownSession(s, req, callers); err != nil {
			return err
		}
		if adopt, err = a.adoptsRole(s, *req.Name, hasOwn); err != nil {
			return err
		}
	}
	timer := req.Every != 0 || !req.At.IsZero()
	if timer {
		if err := a.checkTimer(s, req); err != nil {
			return err
		}
	} else if req.Text != "" {
		return errors.New("a timer's text goes with an interval or a time")
	}
	var lead terminal.ID
	if req.Lead != 0 {
		lead, err = a.checkLead(s.ID, req.Lead)
	} else if adopt {
		lead, err = a.roleLead(s.ID, *req.Name)
	}
	if err != nil {
		return err
	}
	if err := a.applyNameAndTimer(s.ID, req, own, hasOwn, adopt, timer); err != nil {
		return err
	}
	if req.Lead != 0 || req.NoLead {
		return a.setLead(s.ID, lead)
	}
	if adopt && lead == 0 {
		delete(a.leads, s.ID)
	} else if adopt {
		a.leads[s.ID] = lead
	}
	return nil
}

// adoptRoleTerminal attaches the named role to s, which must already be
// running an agent: marks it open, records s.ProjectName on its latest
// session, restores its saved timer, and joins its running lead if any.
func (a *app) adoptRoleTerminal(s *terminal.Session, name string) error {
	if err := a.checkTerminalName(s, name); err != nil {
		return err
	}
	adopt, err := a.adoptsRole(s, name, false)
	if err != nil {
		return err
	}
	if !adopt {
		return fmt.Errorf("no role %q", name)
	}
	lead, err := a.roleLead(s.ID, name)
	if err != nil {
		return err
	}
	if err := a.applyNameAndTimer(s.ID, tool.Request{Name: &name}, roles.Session{}, false, true, false); err != nil {
		return err
	}
	if lead == 0 {
		delete(a.leads, s.ID)
	} else {
		a.leads[s.ID] = lead
	}
	return nil
}

// adoptsRole tells whether naming the terminal so, not by its agent's own
// session, gives it a role, which needs an agent in it.
func (a *app) adoptsRole(s *terminal.Session, name string, hasOwn bool) (bool, error) {
	if _, isRole := a.roles.Named(name); hasOwn || name == "" || !isRole {
		return false, nil
	}
	if _, ok := a.agents[s.ID]; !ok {
		return false, fmt.Errorf("terminal %d runs no agent: a role's name goes to its agent", s.ID)
	}
	return true, nil
}

// applyNameAndTimer updates the terminal's name and timer together with the
// roles book: naming a terminal a role either keeps and saves any timer the
// terminal already carries, or restores the role's saved timer.
func (a *app) applyNameAndTimer(id terminal.ID, req tool.Request, own roles.Session, hasOwn, adopt, timer bool) error {
	book := a.roles
	newName := a.names[id]
	if req.Name != nil {
		newName = *req.Name
		if hasOwn {
			book, newName = takeRole(book, own, newName)
		}
		book = a.renameRoles(book, id, a.names[id], newName, hasOwn)
		if adopt {
			book = roles.SetOpen(book, newName, true)
			if s := a.terminals.Get(id); s != nil && s.ProjectName != "" {
				book = roles.SetSessionProject(book, newName, s.ProjectName)
			}
		}
	}
	role, isRole := book.Named(newName)
	if newName == "" {
		isRole = false
	}
	nextTimer, hasTimer := a.timers[id]
	switch {
	case req.NoTimer:
		hasTimer = false
		if isRole {
			book = roles.SetTimer(book, role.Name, nil)
		}
	case timer:
		next := req.At
		if next.IsZero() {
			next = time.Now().Add(req.Every)
		}
		next = next.Round(0)
		nextTimer = agentTimer{every: req.Every, next: next, text: req.Text}
		if req.Every != 0 {
			nextTimer.from = next
		}
		hasTimer = true
		if isRole {
			book = roles.SetTimer(book, role.Name, roleTimer(nextTimer))
		}
	case req.Name != nil && isRole:
		if hasTimer {
			book = roles.SetTimer(book, role.Name, roleTimer(nextTimer))
		} else if restored, ok := timerFromRole(role.Timer, time.Now()); ok {
			nextTimer, hasTimer = restored, true
		}
	}
	if err := a.setRoles(book); err != nil {
		return fmt.Errorf("role not kept: %w", err)
	}
	if req.Name != nil {
		if newName == "" {
			delete(a.names, id)
		} else {
			a.names[id] = newName
		}
	}
	if hasTimer {
		a.timers[id] = nextTimer
	} else {
		delete(a.timers, id)
	}
	return nil
}

func roleTimer(t agentTimer) *roles.Timer {
	if t.every != 0 {
		from := t.from
		if from.IsZero() {
			from = t.next
		}
		return &roles.Timer{Every: everyLabel(t.every), From: from.Round(0), Text: t.text}
	}
	return &roles.Timer{At: t.next.Round(0), Text: t.text}
}

func timerFromRole(rt *roles.Timer, now time.Time) (agentTimer, bool) {
	if rt == nil {
		return agentTimer{}, false
	}
	if rt.Every != "" {
		every, err := time.ParseDuration(rt.Every)
		if err != nil || tool.CheckEvery(every) != nil || rt.From.IsZero() {
			return agentTimer{}, false
		}
		return agentTimer{every: every, from: rt.From, next: nextSlot(rt.From, every, now), text: rt.Text}, true
	}
	if rt.At.IsZero() {
		return agentTimer{}, false
	}
	return agentTimer{next: rt.At, text: rt.Text}, true
}

// nextSlot returns the earliest time from + k*every (k >= 0) strictly after now.
func nextSlot(from time.Time, every time.Duration, now time.Time) time.Time {
	if from.After(now) {
		return from
	}
	k := now.Sub(from)/every + 1
	return from.Add(k * every)
}

func (a *app) checkTerminalName(s *terminal.Session, name string) error {
	if err := tool.CheckName(name); err != nil {
		return err
	}
	if name == "" { // drops it
		return nil
	}
	for _, other := range a.terminals.All() {
		if other.ID != s.ID && !other.Exited() && strings.EqualFold(a.names[other.ID], name) {
			return fmt.Errorf("name %q is terminal %d's", name, other.ID)
		}
	}
	return nil
}

func (a *app) checkTimer(s *terminal.Session, req tool.Request) error {
	if req.NoTimer {
		return errors.New("a timer cannot be set and dropped at once")
	}
	if req.Every != 0 {
		if err := tool.CheckEvery(req.Every); err != nil {
			return err
		}
	}
	if err := tool.CheckTimerText(req.Text); err != nil {
		return err
	}
	if _, ok := a.agents[s.ID]; !ok {
		return fmt.Errorf("terminal %d runs no agent", s.ID)
	}
	return nil
}

// fireTimers signals each agent whose timer is due once it is idle, as
// watchers are told, with nothing in its input: a signal waits, and comes
// once however many it missed. A periodic timer moves to the next slot in
// memory without rewriting roles; a one-shot timer goes from both memory
// and its role. One whose terminal runs no agent now waits for one. It
// follows publishAgents, for watchers to have been told of the agents polled.
func (a *app) fireTimers(now time.Time) {
	var firedOnce []string
	for id, t := range a.timers {
		s := a.terminals.Get(id)
		if s == nil || s.Exited() || now.Before(t.next) || a.watched.told[id].To != string(agent.Idle) ||
			len(a.heldSends[id]) > 0 || a.hasDraft(s) {
			continue
		}
		s.Send(timerSignal(t))
		if t.every == 0 {
			delete(a.timers, id)
			if r, ok := a.terminalRole(a.roles, id); ok && r.Timer != nil {
				firedOnce = append(firedOnce, r.Name)
			}
			continue
		}
		t.lastFired = now
		if t.from.IsZero() {
			t.next = now.Add(t.every)
		} else {
			t.next = nextSlot(t.from, t.every, now)
		}
		a.timers[id] = t
	}
	if len(firedOnce) == 0 {
		return
	}
	book := a.roles
	for _, name := range firedOnce {
		book = roles.SetTimer(book, name, nil)
	}
	if err := a.setRoles(book); err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Roles not kept", "角色未保存"), err))
	}
}

// timerSignal is what the timer submits: a tag telling it from the user's
// words, then its text.
func timerSignal(t agentTimer) string {
	return strings.TrimSpace(fmt.Sprintf("[jun-timer %s] %s", timerLabel(t), t.text))
}

// timerLabel is the timer's interval, or for one that fires once, its time.
func timerLabel(t agentTimer) string {
	if t.every == 0 {
		return t.next.Format("15:04")
	}
	return everyLabel(t.every)
}

func (a *app) toolTimer(id terminal.ID) *tool.Timer {
	t, ok := a.timers[id]
	if !ok {
		return nil
	}
	timer := &tool.Timer{Next: t.next, Text: t.text}
	if t.every != 0 {
		timer.Every = everyLabel(t.every)
	}
	return timer
}
