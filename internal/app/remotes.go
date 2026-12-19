package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/settings"
	"github.com/bencode/jun/internal/terminal"
)

type remoteKey struct {
	Machine string
	PaneID  string
}

func (k remoteKey) String() string { return k.Machine + "/" + k.PaneID }

type attachBinding struct {
	LocalID    terminal.ID
	TerminalID string // herdr terminal_id captured at attach time
}

// startRemotes starts background SSH tunnels and herdr event sync for every
// configured remote machine. Stopped cleanly by stopRemotes on window close.
func (a *app) startRemotes() {
	if len(a.prefs.Remotes) == 0 || a.runtimeDir == "" {
		return
	}
	var mgr *remote.Manager
	var err error
	mgr, err = remote.NewManager(a.runtimeDir, a.prefs.Remotes, func(remote.Snapshot) {
		if a.window == nil {
			return
		}
		a.window.Update(func() {
			if a.remoteMgr == mgr {
				a.applyRemoteSnapshot(mgr.Snapshot())
			}
		})
	})
	if err != nil {
		log.Printf("Jun: remotes: %v", err)
		a.report(fmt.Errorf("%s: %w", a.text("Remote agents unavailable", "远程 Agent 不可用"), err))
		return
	}
	a.remoteMgr = mgr
	a.remoteSnap = mgr.Snapshot()
	mgr.Start(context.Background())
}

// stopRemotes tears down any active remote tunnels on window close.
func (a *app) stopRemotes() {
	mgr := a.remoteMgr
	a.remoteMgr = nil
	if mgr != nil {
		mgr.Close()
	}
}

// applyRemoteSnapshot updates the UI-thread mirror of remote machines/agents,
// drops attach bindings whose machine went offline, whose pane vanished, or
// whose herdr terminal_id changed (pane_id reuse), and triggers a redraw.
func (a *app) applyRemoteSnapshot(snap remote.Snapshot) {
	a.remoteSnap = snap
	a.stars.pruneRemote(snap)
	live := map[remoteKey]remote.Agent{}
	for _, m := range snap.Machines {
		if m.State != remote.StateConnected {
			continue
		}
		for _, ag := range m.Agents {
			live[remoteKey{Machine: ag.Machine, PaneID: ag.PaneID}] = ag
		}
	}
	for key, b := range a.remoteAttach {
		ag, ok := live[key]
		if !ok || (b.TerminalID != "" && ag.TerminalID != b.TerminalID) {
			a.dropAttach(key)
		}
	}
	if a.window != nil {
		a.window.Invalidate()
	}
}

// dropAttach unbinds key, closes Peek if it shows the bound attach terminal,
// and terminates the local ssh -t attach process so no orphan terminal lingers.
// Detaching local ssh never stops the remote agent inside herdr.
func (a *app) dropAttach(key remoteKey) {
	b, ok := a.remoteAttach[key]
	if !ok {
		return
	}
	delete(a.remoteAttach, key)
	delete(a.attachRemote, b.LocalID)
	if a.peek.id == b.LocalID {
		a.closePeek()
	}
	if s := a.terminals.Get(b.LocalID); s != nil && !s.Exited() {
		if err := endShell(s); err != nil {
			// Fall back to closing through terminal.Store (and removing any bound view)
			// if the shell PID was not yet reported when the machine went offline.
			a.closeTerminalViews(b.LocalID)
			if closeErr := a.terminals.Close(b.LocalID); closeErr != nil {
				log.Printf("Jun: end remote attach %s (#%d): %v (close: %v)", key, b.LocalID, err, closeErr)
			}
		}
	}
}

func (a *app) closeTerminalViews(id terminal.ID) {
	changed := false
	for view, bound := range a.bindings {
		if bound != id {
			continue
		}
		if err := a.state.CloseView(view); err != nil {
			log.Printf("Jun: close remote attach view %d: %v", view, err)
		} else {
			changed = true
		}
		delete(a.bindings, view)
		delete(a.scroll, view)
		delete(a.terminalErrors, view)
	}
	if changed {
		a.layoutChanged()
	}
}

// unbindAttach drops attach bindings for local terminals that just exited.
func (a *app) unbindAttach(ids []terminal.ID) {
	for _, id := range ids {
		key, ok := a.attachRemote[id]
		if !ok {
			continue
		}
		delete(a.attachRemote, id)
		if b, exists := a.remoteAttach[key]; exists && b.LocalID == id {
			delete(a.remoteAttach, key)
		}
		if a.peek.id == id {
			a.closePeek()
		}
	}
}

func (a *app) remoteAgentByKey(key remoteKey) (remote.Agent, settings.Remote, bool) {
	for _, m := range a.remoteSnap.Machines {
		if m.Config.Name != key.Machine || m.State != remote.StateConnected {
			continue
		}
		for _, ag := range m.Agents {
			if ag.PaneID == key.PaneID {
				return ag, m.Config, true
			}
		}
	}
	return remote.Agent{}, settings.Remote{}, false
}

// attachRemoteAgent returns the live local attach terminal for key, or creates
// one running `herdr agent attach` over ssh -t and records the bijection.
func (a *app) attachRemoteAgent(key remoteKey) (terminal.ID, error) {
	if !remote.ValidPaneID(key.PaneID) {
		return 0, fmt.Errorf("invalid remote pane id %q", key.PaneID)
	}
	ag, cfg, ok := a.remoteAgentByKey(key)
	if !ok {
		return 0, fmt.Errorf("remote agent %s is not online", key)
	}
	if b, exists := a.remoteAttach[key]; exists {
		s := a.terminals.Get(b.LocalID)
		if s != nil && !s.Exited() && (b.TerminalID == "" || ag.TerminalID == b.TerminalID) {
			return b.LocalID, nil
		}
		a.dropAttach(key)
	}

	projectName, cwd, err := a.attachTargetDir()
	if err != nil {
		return 0, err
	}
	argv := remoteAttachCommand(cfg.SSH, key.PaneID)
	s, err := a.terminals.CreateRunning(projectName, cwd, argv, a.invalidate())
	if err != nil {
		return 0, fmt.Errorf("attach %s: %w", key, err)
	}
	a.remoteAttach[key] = attachBinding{LocalID: s.ID, TerminalID: ag.TerminalID}
	a.attachRemote[s.ID] = key
	return s.ID, nil
}

var remoteAttachCommand = remoteAttachArgv

// remoteAttachArgv builds the shell-agnostic ssh -t command to attach one
// remote herdr pane via POSIX /bin/sh -c.
func remoteAttachArgv(sshTarget, paneID string) []string {
	remoteCmd := fmt.Sprintf(
		`/bin/sh -c 'PATH="$HOME/.local/bin:/opt/homebrew/bin:/usr/local/bin:$PATH" exec herdr agent attach %s'`,
		paneID,
	)
	return []string{
		"ssh", "-t",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"--", sshTarget, remoteCmd,
	}
}

func (a *app) attachTargetDir() (projectName, cwd string, err error) {
	if p := a.state.CurrentProject(); p != nil && p.CWD != "" {
		return p.Name, p.CWD, nil
	}
	for _, p := range a.state.Projects {
		if p.CWD != "" {
			return p.Name, p.CWD, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("resolve local directory for remote attach: %w", err)
	}
	return "", home, nil
}

func (a *app) peekRemote(key remoteKey) {
	if b, ok := a.remoteAttach[key]; ok && b.LocalID == a.peek.id {
		a.closePeek()
		return
	}
	id, err := a.attachRemoteAgent(key)
	if err != nil {
		a.report(err)
		return
	}
	a.peekAgent(id)
}

func (a *app) revealRemote(key remoteKey) {
	id, err := a.attachRemoteAgent(key)
	if err != nil {
		a.report(err)
		return
	}
	a.revealSession(id)
}

func remoteDisplayName(ag remote.Agent) string {
	if ag.Role != "" {
		return ag.Role
	}
	if ag.Name != "" {
		return ag.Name
	}
	if ag.Title != "" {
		return ag.Title
	}
	if ag.CWD != "" {
		return filepath.Base(ag.CWD)
	}
	return ag.PaneID
}

func remoteDetail(ag remote.Agent) string {
	dir := ""
	if ag.CWD != "" {
		dir = filepath.Base(ag.CWD)
	}
	if dir != "" {
		return fmt.Sprintf("%s · %s · %s · %s", ag.Machine, ag.PaneID, dir, agentName(ag.Kind))
	}
	return fmt.Sprintf("%s · %s · %s", ag.Machine, ag.PaneID, agentName(ag.Kind))
}

func remoteRowTitle(ag remote.Agent) string {
	name := remoteDisplayName(ag)
	if ag.Title == "" || ag.Title == name {
		return ""
	}
	return ag.Title
}
