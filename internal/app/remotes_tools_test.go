package app

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/settings"
	"github.com/bencode/jun/internal/tool"
)

type fakeRemoteToolServer struct {
	sockPath string
	ln       net.Listener

	mu          sync.Mutex
	readText    string
	visibleANSI string
	recentANSI  string
	promptDelay time.Duration
	panes       map[string]map[string]any
	prompts     []string
	closedPanes []string
	onPrompt    func(paneID, text string)
}

func startFakeRemoteToolServer(t *testing.T) *fakeRemoteToolServer {
	t.Helper()
	dir, err := os.MkdirTemp("", "rt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "h.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeRemoteToolServer{
		sockPath: sock,
		ln:       ln,
		panes:    map[string]map[string]any{},
	}
	go s.serve()
	t.Cleanup(func() { _ = ln.Close() })
	return s
}

func (s *fakeRemoteToolServer) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeRemoteToolServer) handle(conn net.Conn) {
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	reply := func(v any) {
		b, _ := json.Marshal(v)
		b = append(b, '\n')
		_, _ = conn.Write(b)
	}

	switch req.Method {
	case "agent.read":
		var p struct {
			Source string `json:"source"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.mu.Lock()
		text := s.readText
		switch p.Source {
		case "visible":
			text = s.visibleANSI
		case "recent":
			text = s.recentANSI
		}
		s.mu.Unlock()
		reply(map[string]any{"id": req.ID, "result": map[string]any{"type": "pane_read", "read": map[string]any{"text": text}}})

	case "agent.prompt":
		var p struct {
			Target string `json:"target"`
			Text   string `json:"text"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.mu.Lock()
		delay := s.promptDelay
		s.prompts = append(s.prompts, p.Target+":"+p.Text)
		cb := s.onPrompt
		s.mu.Unlock()
		if delay > 0 {
			time.Sleep(delay)
		}
		if cb != nil {
			cb(p.Target, p.Text)
		}
		reply(map[string]any{"id": req.ID, "result": map[string]any{"type": "agent_prompted"}})

	case "pane.get":
		var p struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.mu.Lock()
		pane, ok := s.panes[p.PaneID]
		s.mu.Unlock()
		if !ok {
			reply(map[string]any{"id": req.ID, "error": map[string]any{"code": "pane_not_found", "message": "gone"}})
			return
		}
		reply(map[string]any{"id": req.ID, "result": map[string]any{"type": "pane_info", "pane": pane}})

	case "pane.close":
		var p struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.mu.Lock()
		_, ok := s.panes[p.PaneID]
		if ok {
			delete(s.panes, p.PaneID)
			s.closedPanes = append(s.closedPanes, p.PaneID)
		}
		s.mu.Unlock()
		if !ok {
			reply(map[string]any{"id": req.ID, "error": map[string]any{"code": "pane_not_found", "message": "gone"}})
			return
		}
		reply(map[string]any{"id": req.ID, "result": map[string]any{"type": "ok"}})
	}
}

func setupRemoteToolApp(t *testing.T, srv *fakeRemoteToolServer, agents ...remote.Agent) (*app, func(func()) bool) {
	t.Helper()
	a := newApp(t.TempDir())
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{
			{
				Config: settings.Remote{Name: "air", SSH: "newmac"},
				State:  remote.StateConnected,
				Agents: agents,
			},
			{
				Config:    settings.Remote{Name: "gpu", SSH: "gpu-host"},
				State:     remote.StateOffline,
				LastError: "connection refused",
			},
		},
	})
	origLookup := remoteClientLookup
	client := remote.NewClient("air", srv.sockPath)
	remoteClientLookup = func(_ *app, machine string) (*remote.Client, bool) {
		if strings.EqualFold(machine, "air") {
			return client, true
		}
		return nil, false
	}
	t.Cleanup(func() { remoteClientLookup = origLookup })

	var mu sync.Mutex
	onUI := func(fn func()) bool {
		mu.Lock()
		defer mu.Unlock()
		fn()
		return true
	}
	return a, onUI
}

func TestRemoteToolTerminalsAndScreen(t *testing.T) {
	srv := startFakeRemoteToolServer(t)
	srv.readText = "line1\nline2\nline3\n\n"
	a, onUI := setupRemoteToolApp(t, srv,
		remote.Agent{Machine: "air", PaneID: "w1:p2", TerminalID: "t2", Name: "dup", Title: "b", CWD: "/b", Kind: agent.Claude, Status: agent.Idle},
		remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Name: "dup", Title: "a", CWD: "/a", Kind: agent.Agy, Status: agent.Waiting},
	)

	// terminals includes remote online agents sorted by (machine, pane), omitting offline gpu.
	terms := a.toolTerminals(nil, 0)
	if len(terms) != 2 || terms[0].Machine != "air" || terms[0].Pane != "w1:p1" || terms[0].ID != 0 || terms[1].Pane != "w1:p2" {
		t.Fatalf("unexpected terminals: %+v", terms)
	}

	stop := make(chan struct{})
	// screen by pane_id succeeds and trims trailing blank lines.
	resp := a.handleRemoteScreen(stop, onUI, tool.Request{Op: tool.OpScreen, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}, Lines: 2})
	if resp.Error != "" || resp.Screen != "line2\nline3\n" {
		t.Fatalf("remote screen = %+v", resp)
	}

	// Ambiguous name on same machine refuses and lists both pane IDs.
	resp = a.handleRemoteScreen(stop, onUI, tool.Request{Op: tool.OpScreen, Remote: &tool.RemoteRef{Machine: "air", Target: "dup"}, Lines: 10})
	if !strings.Contains(resp.Error, "air/w1:p1") || !strings.Contains(resp.Error, "air/w1:p2") {
		t.Fatalf("expected ambiguity error with pane ids, got %+v", resp)
	}

	// Offline and unknown machines report clear errors.
	resp = a.handleRemoteScreen(stop, onUI, tool.Request{Op: tool.OpScreen, Remote: &tool.RemoteRef{Machine: "gpu", Target: "w1:p1"}, Lines: 10})
	if !strings.Contains(resp.Error, "offline") {
		t.Fatalf("expected offline error, got %+v", resp)
	}
	resp = a.handleRemoteScreen(stop, onUI, tool.Request{Op: tool.OpScreen, Remote: &tool.RemoteRef{Machine: "mars", Target: "w1:p1"}, Lines: 10})
	if !strings.Contains(resp.Error, "no remote machine") {
		t.Fatalf("expected unknown machine error, got %+v", resp)
	}
}

func TestRemoteToolSendDraftRefuseAndDeliver(t *testing.T) {
	origSendWait, origStep := remoteSendWait, remoteSendStepTimeout
	remoteSendWait = 300 * time.Millisecond
	remoteSendStepTimeout = 200 * time.Millisecond
	t.Cleanup(func() {
		remoteSendWait = origSendWait
		remoteSendStepTimeout = origStep
	})

	srv := startFakeRemoteToolServer(t)
	a, onUI := setupRemoteToolApp(t, srv,
		remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Name: "claude-air", Title: "air", CWD: "/air", Kind: agent.Claude, Status: agent.Idle},
	)
	stop := make(chan struct{})

	// 1. Remote pane scrolled up (visible has no input box), but recent has a real user draft -> MUST refuse!
	srv.visibleANSI = "old scrollback line 1\nold scrollback line 2\n"
	srv.recentANSI = "────────\n❯ hello user draft\n────────\n"
	resp := a.handleRemoteSend(stop, onUI, tool.Request{Op: tool.OpSend, Remote: &tool.RemoteRef{Machine: "air", Target: "claude-air"}, Text: "ping"})
	if !strings.Contains(resp.Error, "has text in its input") {
		t.Fatalf("expected draft refusal when scrolled up, got %+v", resp)
	}
	if len(srv.prompts) != 0 {
		t.Fatalf("prompt should not be sent when draft exists: %v", srv.prompts)
	}

	// 2. Dim/muted placeholder only in recent -> HasDraft is false -> sends prompt and observes Working transition.
	srv.recentANSI = "────────\n❯ \x1b[38;5;8mTry \"fix tests\"\x1b[0m\n────────\n"
	srv.onPrompt = func(_, _ string) {
		onUI(func() {
			a.remoteSnap.Machines[0].Agents[0].Status = agent.Working
		})
	}
	resp = a.handleRemoteSend(stop, onUI, tool.Request{Op: tool.OpSend, Remote: &tool.RemoteRef{Machine: "air", Target: "claude-air"}, Text: "ping"})
	if resp.Error != "" || resp.Message != "" {
		t.Fatalf("expected clean send success, got %+v", resp)
	}
	if len(srv.prompts) != 1 || srv.prompts[0] != "w1:p1:ping" {
		t.Fatalf("unexpected prompts: %v", srv.prompts)
	}

	// 3. Agent stays Idle past remoteSendWait -> returns "sent, not started yet" with no error.
	onUI(func() { a.remoteSnap.Machines[0].Agents[0].Status = agent.Idle })
	srv.onPrompt = nil
	resp = a.handleRemoteSend(stop, onUI, tool.Request{Op: tool.OpSend, Remote: &tool.RemoteRef{Machine: "air", Target: "claude-air"}, Text: "ping2"})
	if resp.Error != "" || resp.Message != "sent, not started yet" {
		t.Fatalf("expected 'sent, not started yet', got %+v", resp)
	}

	// 4. Slow agent.prompt exceeding step timeout warns that message may already have been sent.
	srv.mu.Lock()
	srv.promptDelay = 350 * time.Millisecond
	srv.mu.Unlock()
	resp = a.handleRemoteSend(stop, onUI, tool.Request{Op: tool.OpSend, Remote: &tool.RemoteRef{Machine: "air", Target: "claude-air"}, Text: "ping3"})
	if !strings.Contains(resp.Error, "may already have been sent") || !strings.Contains(resp.Error, "screen") {
		t.Fatalf("expected timeout duplicate-send warning, got %+v", resp)
	}
}

func TestRemoteToolStopGuardsTimeoutReuseAndCleanClose(t *testing.T) {
	origTimeout, origPoll, origPanePoll := stopAgentTimeout, stopPollInterval, remoteStopPanePoll
	stopAgentTimeout = 400 * time.Millisecond
	stopPollInterval = 40 * time.Millisecond
	remoteStopPanePoll = 80 * time.Millisecond
	t.Cleanup(func() {
		stopAgentTimeout, stopPollInterval, remoteStopPanePoll = origTimeout, origPoll, origPanePoll
	})

	srv := startFakeRemoteToolServer(t)
	a, onUI := setupRemoteToolApp(t, srv,
		remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Name: "agy-air", Title: "air", CWD: "/air", Kind: agent.Agy, Status: agent.Working},
	)
	stop := make(chan struct{})

	// 1. Refuse working and waiting agents.
	resp := a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if !strings.Contains(resp.Error, "working") {
		t.Fatalf("expected working refusal, got %+v", resp)
	}
	onUI(func() { a.remoteSnap.Machines[0].Agents[0].Status = agent.Waiting })
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if !strings.Contains(resp.Error, "waiting") {
		t.Fatalf("expected waiting refusal, got %+v", resp)
	}

	// 2. Refuse when already stopping or when input holds a draft.
	onUI(func() {
		a.remoteSnap.Machines[0].Agents[0].Status = agent.Idle
		a.remoteStopping[remoteKey{Machine: "air", PaneID: "w1:p1"}] = true
	})
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if !strings.Contains(resp.Error, "already stopping") {
		t.Fatalf("expected already-stopping refusal, got %+v", resp)
	}
	onUI(func() { delete(a.remoteStopping, remoteKey{Machine: "air", PaneID: "w1:p1"}) })

	// Scrolled up (visible has no input box), but recent holds a draft -> stop MUST refuse!
	srv.visibleANSI = "old scrollback\n"
	srv.recentANSI = "────────\n> unsent user draft\n────────\n"
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if !strings.Contains(resp.Error, "has text in its input") {
		t.Fatalf("expected stop draft refusal when scrolled up, got %+v", resp)
	}

	// 3. Refuse when agent does not exit within timeout; NEVER call pane.close!
	srv.recentANSI = "────────\n> \n────────\n"
	srv.panes["w1:p1"] = map[string]any{"pane_id": "w1:p1", "terminal_id": "t1", "agent": "agy"}
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if !strings.Contains(resp.Error, "did not exit within") {
		t.Fatalf("expected timeout error, got %+v", resp)
	}
	if len(srv.closedPanes) != 0 {
		t.Fatalf("pane.close must NEVER be called on timeout, got %v", srv.closedPanes)
	}

	// 4. Pane already gone after /exit (!ps.Exists) -> succeeds without calling pane.close.
	srv.onPrompt = func(_, _ string) {
		srv.mu.Lock()
		delete(srv.panes, "w1:p1")
		srv.mu.Unlock()
	}
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if resp.Error != "" || len(srv.closedPanes) != 0 {
		t.Fatalf("expected clean exit when pane already gone, got resp=%+v closed=%v", resp, srv.closedPanes)
	}

	// 5. pane_id reused with new terminal_id during exit -> succeeds WITHOUT closing the reused pane!
	srv.onPrompt = func(_, _ string) {
		srv.mu.Lock()
		srv.panes["w1:p1"] = map[string]any{"pane_id": "w1:p1", "terminal_id": "t_new", "agent": "claude"}
		srv.mu.Unlock()
	}
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if resp.Error != "" {
		t.Fatalf("expected success when original terminal exited and pane_id reused, got %+v", resp)
	}
	if len(srv.closedPanes) != 0 {
		t.Fatalf("reused pane must NEVER be closed, got %v", srv.closedPanes)
	}

	// 4. Clean exit back to bare shell (same terminal_id, agent=="") -> calls pane.close!
	srv.panes["w1:p1"] = map[string]any{"pane_id": "w1:p1", "terminal_id": "t1", "agent": "agy"}
	srv.onPrompt = func(_, text string) {
		if text != "/exit" {
			t.Errorf("expected /exit for agy, got %q", text)
		}
		srv.mu.Lock()
		srv.panes["w1:p1"] = map[string]any{"pane_id": "w1:p1", "terminal_id": "t1", "agent": ""}
		srv.mu.Unlock()
	}
	resp = a.handleRemoteStop(stop, onUI, tool.Request{Op: tool.OpStop, Remote: &tool.RemoteRef{Machine: "air", Target: "w1:p1"}})
	if resp.Error != "" {
		t.Fatalf("expected clean stop success, got %+v", resp)
	}
	if len(srv.closedPanes) != 1 || srv.closedPanes[0] != "w1:p1" {
		t.Fatalf("expected pane.close on w1:p1, got %v", srv.closedPanes)
	}
}

func TestRemoteRoleDisplayAndResolution(t *testing.T) {
	srv := startFakeRemoteToolServer(t)
	a, _ := setupRemoteToolApp(t, srv,
		remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Role: "星锚", Name: "agy-term-web", Title: "term-web", CWD: "/w/term-web", Kind: agent.Agy, Status: agent.Idle},
		remote.Agent{Machine: "air", PaneID: "w2:p1", TerminalID: "t2", Role: "alpha", Name: "agy-hello", Title: "term-web", CWD: "/w/term-web", Kind: agent.Agy, Status: agent.Idle},
		remote.Agent{Machine: "air", PaneID: "w3:p1", TerminalID: "t3", Name: "alpha", Title: "plain", CWD: "/w/plain", Kind: agent.Claude, Status: agent.Idle},
	)

	// remoteDisplayName prefers synced Role, falling back to Name when Role is empty.
	if got := remoteDisplayName(remote.Agent{Role: "星锚", Name: "agy-term-web", PaneID: "w1:p1"}); got != "星锚" {
		t.Fatalf("remoteDisplayName with Role = %q, want 星锚", got)
	}
	if got := remoteDisplayName(remote.Agent{Name: "agy-plain", PaneID: "w3:p1"}); got != "agy-plain" {
		t.Fatalf("remoteDisplayName without Role = %q, want agy-plain", got)
	}

	// remoteToolTerminals uses Role when present, else Name.
	terms := a.remoteToolTerminals()
	if len(terms) != 3 {
		t.Fatalf("expected 3 remote terminals, got %d", len(terms))
	}
	wantNames := []string{"星锚", "alpha", "alpha"}
	for i, want := range wantNames {
		if terms[i].Name != want {
			t.Fatalf("terminals[%d].Name = %q, want %q", i, terms[i].Name, want)
		}
	}

	// Resolve by Role, by herdr Name fallback, by PaneID, and verify Role precedes Name.
	cases := []struct {
		target   string
		wantPane string
	}{
		{target: "星锚", wantPane: "w1:p1"},
		{target: "agy-term-web", wantPane: "w1:p1"},
		{target: "w1:p1", wantPane: "w1:p1"},
		{target: "ALPHA", wantPane: "w2:p1"}, // Role on w2:p1 wins over Name on w3:p1
		{target: "agy-hello", wantPane: "w2:p1"},
	}
	for _, tc := range cases {
		key, _, _, err := a.resolveRemote(&tool.RemoteRef{Machine: "air", Target: tc.target})
		if err != nil {
			t.Fatalf("resolveRemote(%q) unexpected error: %v", tc.target, err)
		}
		if key.PaneID != tc.wantPane {
			t.Fatalf("resolveRemote(%q) = %q, want %q", tc.target, key.PaneID, tc.wantPane)
		}
	}

	// Duplicate Role on the same machine refuses ambiguity instead of falling through to Name.
	a2, _ := setupRemoteToolApp(t, srv,
		remote.Agent{Machine: "air", PaneID: "w1:p1", Role: "星锚", Name: "agy-1", Kind: agent.Agy, Status: agent.Idle},
		remote.Agent{Machine: "air", PaneID: "w2:p1", Role: "星锚", Name: "agy-2", Kind: agent.Agy, Status: agent.Idle},
		remote.Agent{Machine: "air", PaneID: "w3:p1", Name: "星锚", Kind: agent.Agy, Status: agent.Idle},
	)
	_, _, _, err := a2.resolveRemote(&tool.RemoteRef{Machine: "air", Target: "星锚"})
	if err == nil || !strings.Contains(err.Error(), "air/w1:p1") || !strings.Contains(err.Error(), "air/w2:p1") || strings.Contains(err.Error(), "air/w3:p1") {
		t.Fatalf("expected role ambiguity error for w1:p1 & w2:p1 only, got %v", err)
	}
}
