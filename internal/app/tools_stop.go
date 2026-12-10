package app

import (
	"errors"
	"fmt"
	"syscall"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

var (
	stopAgentTimeout = 8 * time.Second
	stopShellTimeout = 2 * time.Second
	stopPollInterval = 200 * time.Millisecond
)

// handleStop gracefully exits an idle agent in the target terminal (preserving
// its session and marking its role offline via releaseRoles), then ends the
// shell so no empty terminal stays behind. Pure shells end directly. Loops and
// busy, waiting, or draft-holding agents are refused; an agent that does not
// exit within stopAgentTimeout is never force-killed.
func (a *app) handleStop(stop <-chan struct{}, onUI func(func()) bool, req tool.Request, callers []int) tool.Response {
	var id terminal.ID
	var isAgent, selfShell bool
	var err error
	if !onUI(func() { id, isAgent, selfShell, err = a.startStop(req, callers) }) {
		return tool.Response{Error: "Jun is closing"}
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	if selfShell {
		return tool.Response{}
	}
	defer onUI(func() { delete(a.stopping, id) })

	shellExited := false
	if isAgent {
		agentGone := false
		for deadline := time.Now().Add(stopAgentTimeout); time.Now().Before(deadline); {
			if !onUI(func() {
				s := a.terminals.Get(id)
				if s == nil || s.Exited() {
					agentGone, shellExited = true, true
					return
				}
				_, still := a.agents[id]
				agentGone = !still
			}) {
				return tool.Response{Error: "Jun is closing"}
			}
			if agentGone {
				break
			}
			select {
			case <-time.After(stopPollInterval):
			case <-stop:
				return tool.Response{Error: "Jun is closing"}
			}
		}
		if !agentGone {
			return tool.Response{Error: fmt.Sprintf("agent in terminal %d did not exit within %s; check its screen", id, stopAgentTimeout)}
		}
		if !shellExited {
			var shellErr error
			if !onUI(func() {
				if s := a.terminals.Get(id); s == nil || s.Exited() {
					shellExited = true
				} else {
					shellErr = endShell(s)
				}
			}) {
				return tool.Response{Error: "Jun is closing"}
			}
			if shellErr != nil {
				return tool.Response{Error: shellErr.Error()}
			}
		}
	}

	for deadline := time.Now().Add(stopShellTimeout); !shellExited && time.Now().Before(deadline); {
		if !onUI(func() {
			s := a.terminals.Get(id)
			if s == nil || s.Exited() {
				shellExited = true
			}
		}) {
			return tool.Response{Error: "Jun is closing"}
		}
		if shellExited {
			break
		}
		select {
		case <-time.After(50 * time.Millisecond):
		case <-stop:
			return tool.Response{Error: "Jun is closing"}
		}
	}
	if shellExited {
		onUI(func() { a.reapExitedTerminals(a.focusedTerminal) })
		return tool.Response{}
	}
	return tool.Response{Error: fmt.Sprintf("terminal %d did not close within %s", id, stopShellTimeout)}
}

// startStop validates and kicks off stopping the resolved terminal on the UI
// thread. For an idle agent it sends its canonical exit command; for a pure
// shell it ends the shell (deferred briefly when stopping the caller's own
// shell so the client reads its response cleanly).
func (a *app) startStop(req tool.Request, callers []int) (id terminal.ID, isAgent, selfShell bool, err error) {
	s, err := a.resolveTerminal(req.Terminal, req.Name)
	if err != nil {
		return 0, false, false, err
	}
	if _, isLoop := a.loops[s.ID]; isLoop {
		return 0, false, false, fmt.Errorf("terminal %d is a loop; use loop cancel %d", s.ID, s.ID)
	}
	if a.stopping[s.ID] {
		return 0, false, false, fmt.Errorf("terminal %d is already stopping", s.ID)
	}
	info, hasAgent := a.agents[s.ID]
	if !hasAgent {
		if _, ok := s.ShellPID(); !ok {
			return 0, false, false, fmt.Errorf("terminal %d has not started", s.ID)
		}
		a.stopping[s.ID] = true
		if caller, _ := a.toolCaller(callers, req.Caller); caller == s.ID {
			time.AfterFunc(100*time.Millisecond, func() { _ = endShell(s) })
			return s.ID, false, true, nil
		}
		if err := endShell(s); err != nil {
			delete(a.stopping, s.ID)
			return 0, false, false, err
		}
		return s.ID, false, false, nil
	}
	if caller, _ := a.toolCaller(callers, req.Caller); caller == s.ID {
		return 0, false, false, errors.New("cannot stop your own agent; ask another terminal to stop it once idle")
	}
	switch info.Status {
	case agent.Working:
		return 0, false, false, fmt.Errorf("terminal %d is working; wait until it is idle", s.ID)
	case agent.Waiting:
		return 0, false, false, fmt.Errorf("terminal %d is waiting for the user", s.ID)
	}
	if a.hasDraft(s) {
		return 0, false, false, fmt.Errorf("terminal %d has text in its input", s.ID)
	}
	if len(a.heldSends[s.ID]) > 0 {
		return 0, false, false, fmt.Errorf("terminal %d has messages waiting to be sent", s.ID)
	}
	cmd := agent.ExitCommand(info.Kind)
	if cmd == "" {
		return 0, false, false, fmt.Errorf("terminal %d runs an unsupported agent %q", s.ID, info.Kind)
	}
	a.stopping[s.ID] = true
	s.Send(cmd)
	return s.ID, true, false, nil
}

// endShell sends SIGHUP to the terminal's process group, as closing a loop's
// terminal does.
func endShell(s *terminal.Session) error {
	pid, ok := s.ShellPID()
	if !ok {
		return fmt.Errorf("terminal %d has not started", s.ID)
	}
	if err := syscall.Kill(-pid, syscall.SIGHUP); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("end terminal %d: %w", s.ID, err)
	}
	return nil
}
