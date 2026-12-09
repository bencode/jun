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
// interval, or once for none.
type agentTimer struct {
	every time.Duration
	next  time.Time
	text  string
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
	if req.Name != nil {
		if err := a.nameTerminal(s.ID, *req.Name, own, hasOwn, adopt); err != nil {
			return err
		}
	}
	a.updateTimer(s.ID, req, timer)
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

// nameTerminal gives the terminal the name, or drops it for none, with the
// roles that follow: the session's, when its agent names itself, or the
// role it adopts, opened.
func (a *app) nameTerminal(id terminal.ID, name string, own roles.Session, hasOwn, adopt bool) error {
	book := a.roles
	if hasOwn {
		book, name = takeRole(book, own, name)
	}
	book = a.renameRoles(book, id, a.names[id], name, hasOwn)
	if adopt {
		book = roles.SetOpen(book, name, true)
	}
	if err := a.setRoles(book); err != nil {
		return fmt.Errorf("role not kept: %w", err)
	}
	if name == "" {
		delete(a.names, id)
	} else {
		a.names[id] = name
	}
	return nil
}

// updateTimer drops the terminal's timer, or sets it, as checked.
func (a *app) updateTimer(id terminal.ID, req tool.Request, timer bool) {
	if req.NoTimer {
		delete(a.timers, id)
	}
	if timer {
		next := req.At
		if next.IsZero() {
			next = time.Now().Add(req.Every)
		}
		a.timers[id] = agentTimer{every: req.Every, next: next, text: req.Text}
	}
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
// once however many it missed. A timer then goes, or is due an interval on.
// One whose terminal runs no agent now waits for one. It follows
// publishAgents, for watchers to have been told of the agents polled.
func (a *app) fireTimers(now time.Time) {
	for id, t := range a.timers {
		s := a.terminals.Get(id)
		if s == nil || s.Exited() || now.Before(t.next) || a.watched.told[id].To != string(agent.Idle) ||
			len(a.heldSends[id]) > 0 || a.hasDraft(s) {
			continue
		}
		s.Send(timerSignal(t))
		if t.every == 0 {
			delete(a.timers, id)
			continue
		}
		t.next = now.Add(t.every)
		a.timers[id] = t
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
