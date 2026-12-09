package app

import (
	"errors"
	"fmt"

	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// lead is the terminal of the agent that leads the terminal, while it
// runs: ids are not used again, so a lead that ended leads nothing.
func (a *app) lead(id terminal.ID) terminal.ID {
	lead := a.leads[id]
	if s := a.terminals.Get(lead); s == nil || s.Exited() {
		return 0
	}
	return lead
}

// toolJoin makes the agent in the terminal of the request the caller's
// lead, in place of any other, and its role the lead of the caller's.
func (a *app) toolJoin(req tool.Request, callers []int) error {
	caller, err := a.toolCaller(callers, req.Caller)
	if err != nil {
		return err
	}
	lead, err := a.checkLead(caller, req.Terminal)
	if err != nil {
		return err
	}
	return a.setLead(caller, lead)
}

// toolLeave drops the caller's lead, if it has one, and its role's.
func (a *app) toolLeave(req tool.Request, callers []int) error {
	caller, err := a.toolCaller(callers, req.Caller)
	if err != nil {
		return err
	}
	return a.setLead(caller, 0)
}

// checkLead is the terminal of the id, to lead the terminal, unless it
// runs no agent, is that terminal, or one that terminal leads, however far
// down.
func (a *app) checkLead(id terminal.ID, leadID uint64) (terminal.ID, error) {
	lead, err := a.toolTerminal(leadID)
	if err != nil {
		return 0, err
	}
	if _, ok := a.agents[lead.ID]; !ok {
		return 0, fmt.Errorf("terminal %d runs no agent", lead.ID)
	}
	if lead.ID == id {
		return 0, errors.New("a terminal cannot join itself")
	}
	for above := a.lead(lead.ID); above != 0; above = a.lead(above) {
		if above == id {
			return 0, fmt.Errorf("terminal %d is led by terminal %d", lead.ID, id)
		}
	}
	return lead.ID, nil
}

// setLead makes the lead the terminal's, in place of any other, or drops
// it for none, and records it as its role's.
func (a *app) setLead(id, lead terminal.ID) error {
	if lead == 0 {
		delete(a.leads, id)
	} else {
		a.leads[id] = lead
	}
	return a.keepLead(id, lead)
}

// roleLead is the running terminal of the lead of the role of the name, to
// lead the terminal given that name, or none when the role reports to none
// or its lead runs nowhere.
func (a *app) roleLead(id terminal.ID, name string) (terminal.ID, error) {
	r, _ := a.roles.Named(name)
	l, ok := a.roles.Role(r.Lead)
	if !ok {
		return 0, nil
	}
	held := a.heldTerminals()[roles.Key(l.Name)]
	if held == 0 {
		return 0, nil
	}
	return a.checkLead(id, uint64(held))
}
