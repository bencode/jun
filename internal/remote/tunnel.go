package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/bencode/jun/internal/settings"
)

const (
	probeTimeout       = 15 * time.Second
	tunnelDialWait     = 15 * time.Second
	tunnelDialStep     = 100 * time.Millisecond
	backoffInitial     = 1 * time.Second
	backoffMax         = 30 * time.Second
	killGracePeriod    = 500 * time.Millisecond
	paneRefreshTimeout = 2 * time.Second
)

// procWait tracks an async subprocess Wait() so multiple observers
// (waitSocketReady, sshErrOr, syncSocket, stopProcess) can read exit status
// non-destructively without deadlocking.
type procWait struct {
	done chan struct{}
	err  error
}

func watchProcess(cmd *exec.Cmd) *procWait {
	pw := &procWait{done: make(chan struct{})}
	go func() {
		pw.err = cmd.Wait()
		close(pw.done)
	}()
	return pw
}

type tunnel struct {
	cfg       settings.Remote
	localSock string
	client    *Client
	mgr       *Manager

	mu           sync.RWMutex
	remoteSocket string // configured or cached probed absolute path
	state        ConnState
	lastError    string
	agents       map[string]Agent // by PaneID
}

func newTunnel(mgr *Manager, cfg settings.Remote, localSock string) *tunnel {
	return &tunnel{
		cfg:          cfg,
		localSock:    localSock,
		client:       NewClient(cfg.Name, localSock),
		mgr:          mgr,
		remoteSocket: cfg.Socket,
		state:        StateConnecting,
		agents:       map[string]Agent{},
	}
}

func (t *tunnel) snapshot() MachineSnapshot {
	t.mu.RLock()
	defer t.mu.RUnlock()
	snap := MachineSnapshot{
		Config:    t.cfg,
		State:     t.state,
		LastError: t.lastError,
	}
	if t.state == StateConnected {
		snap.Agents = make([]Agent, 0, len(t.agents))
		for _, a := range t.agents {
			snap.Agents = append(snap.Agents, a)
		}
		slices.SortFunc(snap.Agents, func(x, y Agent) int { return strings.Compare(x.PaneID, y.PaneID) })
	}
	return snap
}

func (t *tunnel) connectedClient() (*Client, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.state != StateConnected {
		return nil, false
	}
	return t.client, true
}

func (t *tunnel) setState(state ConnState, errText string, clearAgents bool) {
	t.mu.Lock()
	t.state = state
	t.lastError = errText
	if clearAgents {
		clear(t.agents)
	}
	t.mu.Unlock()
	t.mgr.notify()
}

func (t *tunnel) replaceAgents(agents []Agent) {
	t.mu.Lock()
	next := make(map[string]Agent, len(agents))
	for _, a := range agents {
		next[a.PaneID] = a
	}
	t.agents = next
	t.state = StateConnected
	t.lastError = ""
	t.mu.Unlock()
	t.mgr.notify()
}

func (t *tunnel) run(ctx context.Context) {
	backoff := backoffInitial
	for {
		if ctx.Err() != nil {
			return
		}
		t.setState(StateConnecting, "", true)
		connected, err := t.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if connected {
			backoff = backoffInitial
		}
		errMsg := "disconnected"
		if err != nil {
			errMsg = strings.TrimSpace(err.Error())
		}
		t.setState(StateOffline, errMsg, true)

		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff = min(backoff*2, backoffMax)
	}
}

func (t *tunnel) runOnce(ctx context.Context) (wasConnected bool, err error) {
	remoteSock, err := t.resolveRemoteSocket(ctx)
	if err != nil {
		return false, err
	}
	if err := os.Remove(t.localSock); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("remove stale socket: %w", err)
	}
	defer func() { _ = os.Remove(t.localSock) }()

	cmd, stderr, err := startSSHTunnel(t.cfg.SSH, t.localSock, remoteSock)
	if err != nil {
		return false, err
	}
	pw := watchProcess(cmd)
	defer stopProcess(cmd, pw)

	if err := waitSocketReady(ctx, t.localSock, pw, stderr); err != nil {
		return false, err
	}
	return t.syncSocket(ctx, pw, stderr)
}

func (t *tunnel) syncSocket(ctx context.Context, pw *procWait, stderr *syncBuffer) (wasConnected bool, err error) {
	// Keep the SSH tunnel open across resubscribe cycles when new agent panes appear.
	for {
		subCtx, subCancel := context.WithCancel(ctx)
		watchStop := make(chan struct{})
		if pw != nil {
			go func() {
				select {
				case <-pw.done:
					subCancel()
				case <-watchStop:
				}
			}()
		}
		initial, err := t.client.ListAgents(subCtx)
		if err != nil {
			close(watchStop)
			subCancel()
			return wasConnected, sshErrOr(err, pw, stderr)
		}
		paneIDs := make([]string, len(initial))
		for i, a := range initial {
			paneIDs[i] = a.PaneID
		}

		resubNeeded := false
		subErr := t.client.Subscribe(subCtx, paneIDs, func() {
			// Reconcile once after subscription_started to close any window before subscribe.
			if refreshed, err := t.client.ListAgents(subCtx); err == nil {
				t.replaceAgents(refreshed)
				wasConnected = true
				for _, a := range refreshed {
					if !slices.Contains(paneIDs, a.PaneID) {
						resubNeeded = true
						subCancel()
						return
					}
				}
			} else if subCtx.Err() == nil {
				t.replaceAgents(initial)
				wasConnected = true
			}
		}, func(ev Event) {
			if t.applyEvent(subCtx, ev, paneIDs) {
				resubNeeded = true
				subCancel()
			}
		})
		close(watchStop)
		subCancel()

		if resubNeeded && ctx.Err() == nil && (pw == nil || !pw.exited()) {
			continue
		}
		if ctx.Err() != nil {
			return wasConnected, ctx.Err()
		}
		return wasConnected, sshErrOr(subErr, pw, stderr)
	}
}

// applyEvent applies one subscription event and reports whether Subscribe
// should re-open to add a per-pane status subscription for a newly detected pane.
func (t *tunnel) applyEvent(ctx context.Context, ev Event, subscribedPanes []string) bool {
	if ev.PaneID == "" {
		return false
	}
	switch ev.Kind {
	case "pane.closed", "pane.exited":
		t.mu.Lock()
		_, existed := t.agents[ev.PaneID]
		delete(t.agents, ev.PaneID)
		t.mu.Unlock()
		if existed {
			t.mgr.notify()
		}
		return false

	case "pane.agent_detected":
		_, ok := MapKind(ev.Agent)
		if ev.Released || !ok {
			t.mu.Lock()
			_, existed := t.agents[ev.PaneID]
			delete(t.agents, ev.PaneID)
			t.mu.Unlock()
			if existed {
				t.mgr.notify()
			}
			return false
		}
		ag, found, err := t.client.GetAgent(ctx, ev.PaneID)
		if err != nil || !found {
			if err == nil && !found {
				t.mu.Lock()
				_, existed := t.agents[ev.PaneID]
				delete(t.agents, ev.PaneID)
				t.mu.Unlock()
				if existed {
					t.mgr.notify()
				}
			}
			return false
		}
		t.mu.Lock()
		t.agents[ag.PaneID] = ag
		t.mu.Unlock()
		t.mgr.notify()
		return !slices.Contains(subscribedPanes, ag.PaneID)

	case "pane.agent_status_changed":
		// herdr's PaneAgentStatusChangedEvent uses skip_serializing_if = Option::is_none,
		// so an omitted or empty agent field means no agent runs in the pane.
		kind, ok := MapKind(ev.Agent)
		if !ok {
			t.mu.Lock()
			_, existed := t.agents[ev.PaneID]
			delete(t.agents, ev.PaneID)
			t.mu.Unlock()
			if existed {
				t.mgr.notify()
			}
			return false
		}
		t.mu.Lock()
		ag, exists := t.agents[ev.PaneID]
		if exists {
			ag.Kind = kind
			ag.Status = MapStatus(ev.AgentStatus)
			ag.RawStatus = ev.AgentStatus
			if title := strings.TrimSpace(ev.Title); title != "" {
				ag.Title = title
			}
			t.agents[ev.PaneID] = ag
			t.mu.Unlock()
			t.mgr.notify()
			return false
		}
		t.mu.Unlock()
		if fetched, found, err := t.client.GetAgent(ctx, ev.PaneID); err == nil && found {
			t.mu.Lock()
			t.agents[fetched.PaneID] = fetched
			t.mu.Unlock()
			t.mgr.notify()
			return !slices.Contains(subscribedPanes, fetched.PaneID)
		}
		return false

	case "pane.updated":
		kind, ok := MapKind(ev.Agent)
		t.mu.Lock()
		ag, exists := t.agents[ev.PaneID]
		if ev.HasAgent && !ok {
			if exists {
				delete(t.agents, ev.PaneID)
				t.mu.Unlock()
				t.mgr.notify()
				return false
			}
			t.mu.Unlock()
			return false
		}
		if !exists {
			t.mu.Unlock()
			return false
		}
		newTitle := strings.TrimSpace(ev.Title)
		titleChanged := newTitle != "" && newTitle != ag.Title
		if ok {
			ag.Kind = kind
		}
		if ev.TerminalID != "" {
			ag.TerminalID = ev.TerminalID
		}
		if name := strings.TrimSpace(ev.Name); name != "" {
			ag.Name = name
		}
		if newTitle != "" {
			ag.Title = newTitle
		}
		if ev.CWD != "" {
			ag.CWD = ev.CWD
		}
		if ev.AgentStatus != "" {
			ag.Status = MapStatus(ev.AgentStatus)
			ag.RawStatus = ev.AgentStatus
		}
		t.agents[ev.PaneID] = ag
		t.mu.Unlock()
		t.mgr.notify()

		// Skip GetAgent on OSC title-only bursts (herdr terminal_titles.rs:73);
		// otherwise refresh synchronously so agent renames update Agent.Name.
		if titleChanged {
			return false
		}
		refreshCtx, cancel := context.WithTimeout(ctx, paneRefreshTimeout)
		fetched, found, err := t.client.GetAgent(refreshCtx, ev.PaneID)
		cancel()
		if err != nil {
			// Keep the already-patched row; never drop event fields or delete on RPC error.
			return false
		}
		t.mu.Lock()
		if !found {
			_, still := t.agents[ev.PaneID]
			delete(t.agents, ev.PaneID)
			t.mu.Unlock()
			if still {
				t.mgr.notify()
			}
			return false
		}
		t.agents[fetched.PaneID] = fetched
		t.mu.Unlock()
		t.mgr.notify()
		return false
	}
	return false
}

func (t *tunnel) resolveRemoteSocket(ctx context.Context) (string, error) {
	t.mu.RLock()
	sock := t.remoteSocket
	t.mu.RUnlock()
	if sock != "" {
		return sock, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, "ssh",
		"-n",
		"-o", "BatchMode=yes",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-o", "ConnectTimeout=8",
		"--", t.cfg.SSH,
		`/bin/sh -c 'printf %s "$HOME/.config/herdr/herdr.sock"'`,
	)
	cmd.WaitDelay = killGracePeriod
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("probe remote socket: %s", msg)
	}
	sock = strings.TrimSpace(out.String())
	if !strings.HasPrefix(sock, "/") || strings.ContainsFunc(sock, unicode.IsControl) {
		return "", fmt.Errorf("invalid probed socket path %q", sock)
	}
	t.mu.Lock()
	t.remoteSocket = sock
	t.mu.Unlock()
	return sock, nil
}

func startSSHTunnel(sshTarget, localSock, remoteSock string) (*exec.Cmd, *syncBuffer, error) {
	cmd := exec.Command("ssh",
		"-N",
		"-o", "BatchMode=yes",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=8",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-L", localSock+":"+remoteSock,
		"--", sshTarget,
	)
	cmd.WaitDelay = killGracePeriod
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("start ssh tunnel: %w", err)
	}
	return cmd, stderr, nil
}

func (pw *procWait) exited() bool {
	if pw == nil {
		return false
	}
	select {
	case <-pw.done:
		return true
	default:
		return false
	}
}

func waitSocketReady(ctx context.Context, localSock string, pw *procWait, stderr *syncBuffer) error {
	deadline := time.Now().Add(tunnelDialWait)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-pw.done:
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("ssh tunnel exited: %s", msg)
			}
			if pw.err != nil {
				return fmt.Errorf("ssh tunnel exited: %w", pw.err)
			}
			return errors.New("ssh tunnel exited unexpectedly")
		default:
		}
		conn, err := net.DialTimeout("unix", localSock, 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for forwarded socket: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-pw.done:
		case <-time.After(tunnelDialStep):
		}
	}
}

func sshErrOr(err error, pw *procWait, stderr *syncBuffer) error {
	if pw != nil && pw.exited() {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("ssh tunnel exited: %s", msg)
		}
		if pw.err != nil {
			return fmt.Errorf("ssh tunnel exited: %w", pw.err)
		}
	}
	return err
}

func stopProcess(cmd *exec.Cmd, pw *procWait) {
	if cmd == nil || cmd.Process == nil || pw == nil {
		return
	}
	if pw.exited() {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-pw.done:
		return
	case <-time.After(killGracePeriod):
		_ = cmd.Process.Kill()
		<-pw.done
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
