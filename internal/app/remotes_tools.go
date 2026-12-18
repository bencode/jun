package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/tool"
)

var (
	remoteRPCTimeout      = 8 * time.Second
	remoteOpBudget        = 13 * time.Second // fits under tool.exchangeTimeout (15s)
	remoteSendStepTimeout = 4 * time.Second
	remoteStopStepTimeout = 3 * time.Second
	remoteCloseTimeout    = 3 * time.Second
	remoteSendWait        = 5 * time.Second
	remoteStopPanePoll    = time.Second
	remoteDraftLines      = 30
)

// remoteClientLookup resolves a connected remote.Client by machine name.
// Tests may override this hook to bind a local fake herdr Unix socket.
var remoteClientLookup = func(a *app, machine string) (*remote.Client, bool) {
	if a.remoteMgr == nil {
		return nil, false
	}
	return a.remoteMgr.Client(machine)
}

func (a *app) remoteToolTerminals() []tool.Terminal {
	var out []tool.Terminal
	for _, m := range a.remoteSnap.Machines {
		if m.State != remote.StateConnected {
			continue
		}
		for _, ag := range m.Agents {
			out = append(out, tool.Terminal{
				Machine: ag.Machine,
				Pane:    ag.PaneID,
				Name:    cmp.Or(ag.Role, ag.Name),
				Dir:     ag.CWD,
				Title:   ag.Title,
				Agent:   string(ag.Kind),
				Status:  string(ag.Status),
			})
		}
	}
	slices.SortFunc(out, func(x, y tool.Terminal) int {
		return cmp.Or(strings.Compare(x.Machine, y.Machine), strings.Compare(x.Pane, y.Pane))
	})
	return out
}

// resolveRemote runs on the UI thread to resolve <machine>/<pane_id|name> into
// its canonical remoteKey, live Agent snapshot, and goroutine-safe Client.
func (a *app) resolveRemote(ref *tool.RemoteRef) (remoteKey, remote.Agent, *remote.Client, error) {
	if ref == nil || ref.Machine == "" || ref.Target == "" {
		return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("remote target must be <machine>/<pane-or-name>")
	}
	var machine *remote.MachineSnapshot
	for i := range a.remoteSnap.Machines {
		if strings.EqualFold(a.remoteSnap.Machines[i].Config.Name, ref.Machine) {
			machine = &a.remoteSnap.Machines[i]
			break
		}
	}
	if machine == nil {
		return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("no remote machine named %q", ref.Machine)
	}
	if machine.State != remote.StateConnected {
		reason := cmp.Or(machine.LastError, "connecting")
		return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("remote machine %q is offline: %s", machine.Config.Name, reason)
	}
	client, ok := remoteClientLookup(a, machine.Config.Name)
	if !ok || client == nil {
		return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("remote machine %q is offline", machine.Config.Name)
	}

	// Exact pane_id match first.
	for _, ag := range machine.Agents {
		if ag.PaneID == ref.Target {
			return remoteKey{Machine: machine.Config.Name, PaneID: ag.PaneID}, ag, client, nil
		}
	}
	// Case-insensitive role match second, then herdr handle name third; refuse ambiguity within each tier.
	for _, field := range []func(remote.Agent) string{
		func(ag remote.Agent) string { return ag.Role },
		func(ag remote.Agent) string { return ag.Name },
	} {
		var matches []remote.Agent
		for _, ag := range machine.Agents {
			if v := field(ag); v != "" && strings.EqualFold(v, ref.Target) {
				matches = append(matches, ag)
			}
		}
		if len(matches) == 1 {
			ag := matches[0]
			return remoteKey{Machine: machine.Config.Name, PaneID: ag.PaneID}, ag, client, nil
		}
		if len(matches) > 1 {
			ids := make([]string, len(matches))
			for i, ag := range matches {
				ids[i] = machine.Config.Name + "/" + ag.PaneID
			}
			return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("multiple agents named %q on %s: %s; use the pane id", ref.Target, machine.Config.Name, strings.Join(ids, ", "))
		}
	}
	return remoteKey{}, remote.Agent{}, nil, fmt.Errorf("no agent %q on remote machine %q", ref.Target, machine.Config.Name)
}

func remoteRPCContext(stop <-chan struct{}, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

func isTimeoutError(ctx context.Context, err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func remoteStepContext(stop <-chan struct{}, opDeadline time.Time, stepMax time.Duration) (context.Context, context.CancelFunc, bool) {
	rem := time.Until(opDeadline)
	if rem <= 0 {
		return nil, func() {}, false
	}
	ctx, cancel := remoteRPCContext(stop, min(stepMax, rem))
	return ctx, cancel, true
}

func (a *app) handleRemoteScreen(stop <-chan struct{}, onUI func(func()) bool, req tool.Request) tool.Response {
	var key remoteKey
	var client *remote.Client
	var err error
	if !onUI(func() { key, _, client, err = a.resolveRemote(req.Remote) }) {
		return tool.Response{Error: "Jun is closing"}
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	ctx, cancel := remoteRPCContext(stop, remoteRPCTimeout)
	defer cancel()
	text, err := client.Read(ctx, key.PaneID, "recent_unwrapped", req.Lines, "text", true)
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	return tool.Response{Screen: tool.Tail(text, req.Lines)}
}

func (a *app) handleRemoteSend(stop <-chan struct{}, onUI func(func()) bool, req tool.Request) tool.Response {
	if len(req.Text) == 0 || len(req.Text) > tool.MaxText {
		return tool.Response{Error: fmt.Sprintf("text must be 1 to %d bytes", tool.MaxText)}
	}
	opDeadline := time.Now().Add(remoteOpBudget)
	var key remoteKey
	var info remote.Agent
	var client *remote.Client
	var err error
	if !onUI(func() { key, info, client, err = a.resolveRemote(req.Remote) }) {
		return tool.Response{Error: "Jun is closing"}
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}

	readCtx, readCancel, ok := remoteStepContext(stop, opDeadline, remoteSendStepTimeout)
	if !ok {
		return tool.Response{Error: fmt.Sprintf("remote send to %s timed out before reading input", key)}
	}
	// Use "recent" (not "visible") so draft detection still sees the bottom input
	// box even when the remote pane is scrolled up in scrollback.
	ansi, err := client.Read(readCtx, key.PaneID, "recent", remoteDraftLines, "ansi", false)
	readCancel()
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	if agent.HasDraft(info.Kind, []byte(ansi)) {
		return tool.Response{Error: fmt.Sprintf("remote agent %s has text in its input", key)}
	}

	promptCtx, promptCancel, ok := remoteStepContext(stop, opDeadline, remoteSendStepTimeout)
	if !ok {
		return tool.Response{Error: fmt.Sprintf("remote send to %s timed out before sending", key)}
	}
	err = client.Prompt(promptCtx, key.PaneID, req.Text)
	timedOut := isTimeoutError(promptCtx, err)
	promptCancel()
	if err != nil {
		if timedOut {
			return tool.Response{Error: fmt.Sprintf("remote send to %s timed out; the message may already have been sent, check its screen before retrying", key)}
		}
		return tool.Response{Error: err.Error()}
	}

	waitDeadline := time.Now().Add(remoteSendWait)
	if opDeadline.Before(waitDeadline) {
		waitDeadline = opDeadline
	}
	for time.Now().Before(waitDeadline) {
		var working bool
		if !onUI(func() {
			ag, _, ok := a.remoteAgentByKey(key)
			working = ok && ag.Status == agent.Working && (info.TerminalID == "" || ag.TerminalID == info.TerminalID)
		}) {
			return tool.Response{Error: "Jun is closing"}
		}
		if working {
			return tool.Response{}
		}
		select {
		case <-time.After(100 * time.Millisecond):
		case <-stop:
			return tool.Response{Error: "Jun is closing"}
		}
	}
	return tool.Response{Message: "sent, not started yet"}
}

func (a *app) handleRemoteStop(stop <-chan struct{}, onUI func(func()) bool, req tool.Request) tool.Response {
	opDeadline := time.Now().Add(remoteOpBudget)
	var key remoteKey
	var info remote.Agent
	var client *remote.Client
	var exitCmd string
	var err error
	if !onUI(func() {
		key, info, client, err = a.resolveRemote(req.Remote)
		if err != nil {
			return
		}
		exitCmd, err = a.validateRemoteStop(key, info)
	}) {
		return tool.Response{Error: "Jun is closing"}
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}

	readCtx, readCancel, ok := remoteStepContext(stop, opDeadline, remoteStopStepTimeout)
	if !ok {
		return tool.Response{Error: fmt.Sprintf("remote stop for %s timed out before reading input", key)}
	}
	ansi, err := client.Read(readCtx, key.PaneID, "recent", remoteDraftLines, "ansi", false)
	readCancel()
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	if agent.HasDraft(info.Kind, []byte(ansi)) {
		return tool.Response{Error: fmt.Sprintf("remote agent %s has text in its input", key)}
	}

	// Re-check guards and claim remoteStopping[key] atomically on the UI thread.
	if !onUI(func() {
		ag, _, ok := a.remoteAgentByKey(key)
		if !ok || ag.Kind != info.Kind || (info.TerminalID != "" && ag.TerminalID != info.TerminalID) {
			err = fmt.Errorf("remote agent %s is no longer running", key)
			return
		}
		exitCmd, err = a.validateRemoteStop(key, ag)
		if err != nil {
			return
		}
		a.remoteStopping[key] = true
	}) {
		return tool.Response{Error: "Jun is closing"}
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	defer onUI(func() { delete(a.remoteStopping, key) })

	promptCtx, promptCancel, ok := remoteStepContext(stop, opDeadline, remoteStopStepTimeout)
	if !ok {
		return tool.Response{Error: fmt.Sprintf("remote stop for %s timed out before sending exit command", key)}
	}
	err = client.Prompt(promptCtx, key.PaneID, exitCmd)
	timedOut := isTimeoutError(promptCtx, err)
	promptCancel()
	if err != nil {
		if timedOut {
			return tool.Response{Error: fmt.Sprintf("remote stop for %s timed out sending exit command; check its screen before retrying", key)}
		}
		return tool.Response{Error: err.Error()}
	}

	// Reserve at least 1s of the total budget for ClosePane when enough budget remains.
	waitLimit := stopAgentTimeout
	if rem := time.Until(opDeadline) - time.Second; rem < waitLimit {
		waitLimit = max(rem, 0)
	}
	exited, samePane, err := a.waitRemoteAgentExit(stop, onUI, key, info.TerminalID, client, waitLimit)
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	if !exited {
		return tool.Response{Error: fmt.Sprintf("remote agent %s did not exit within %s; check its screen", key, stopAgentTimeout)}
	}
	if samePane {
		closeCtx, closeCancel, ok := remoteStepContext(stop, opDeadline, remoteCloseTimeout)
		if !ok {
			return tool.Response{Error: fmt.Sprintf("remote agent %s exited, but closing pane timed out; check its screen", key)}
		}
		err = client.ClosePane(closeCtx, key.PaneID)
		closeCancel()
		if err != nil {
			return tool.Response{Error: err.Error()}
		}
	}
	return tool.Response{}
}

func (a *app) validateRemoteStop(key remoteKey, info remote.Agent) (string, error) {
	if a.remoteStopping[key] {
		return "", fmt.Errorf("remote agent %s is already stopping", key)
	}
	switch info.Status {
	case agent.Working:
		return "", fmt.Errorf("remote agent %s is working; wait until it is idle", key)
	case agent.Waiting:
		return "", fmt.Errorf("remote agent %s is waiting for the user", key)
	}
	cmd := agent.ExitCommand(info.Kind)
	if cmd == "" {
		return "", fmt.Errorf("remote agent %s runs an unsupported agent %q", key, info.Kind)
	}
	return cmd, nil
}

func (a *app) waitRemoteAgentExit(stop <-chan struct{}, onUI func(func()) bool, key remoteKey, origTID string, client *remote.Client, waitLimit time.Duration) (exited, samePane bool, err error) {
	lastPaneCheck := time.Time{}
	wasInSnap := true
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); {
		var inSnap bool
		if !onUI(func() {
			ag, _, ok := a.remoteAgentByKey(key)
			inSnap = ok && (origTID == "" || ag.TerminalID == origTID)
		}) {
			return false, false, fmt.Errorf("Jun is closing")
		}
		justDropped := wasInSnap && !inSnap
		wasInSnap = inSnap
		if justDropped || time.Since(lastPaneCheck) >= remoteStopPanePoll {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				break
			}
			lastPaneCheck = time.Now()
			paneCtx, paneCancel := remoteRPCContext(stop, min(remoteCloseTimeout, remaining))
			ps, paneErr := client.GetPane(paneCtx, key.PaneID)
			paneCancel()
			if paneErr == nil {
				if !ps.Exists {
					return true, false, nil
				}
				if origTID != "" && ps.TerminalID != origTID {
					return true, false, nil // pane_id reused; never close new pane
				}
				if ps.RawAgent == "" {
					return true, true, nil // original agent cleanly exited to bare shell
				}
			}
		}
		select {
		case <-time.After(stopPollInterval):
		case <-stop:
			return false, false, fmt.Errorf("Jun is closing")
		}
	}
	return false, false, nil
}
