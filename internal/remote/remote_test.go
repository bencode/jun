package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/settings"
)

type fakeHerdr struct {
	t        *testing.T
	sockPath string
	ln       net.Listener

	mu           sync.Mutex
	agents       map[string]wireAgent
	panes        map[string]wireAgent // includes bare shell panes (agent == "")
	getAgentErr  bool                 // when true, agent.get returns internal_error
	readText     string
	lastRead     map[string]any
	lastPrompt   map[string]any
	closedPanes  []string
	subConns     []net.Conn
	subConnected chan struct{}
}

func startFakeHerdr(t *testing.T) *fakeHerdr {
	t.Helper()
	// Short temp dir keeps Unix socket path under macOS's 104-byte sun_path limit.
	dir, err := os.MkdirTemp("", "hr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "h.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeHerdr{
		t:            t,
		sockPath:     sock,
		ln:           ln,
		agents:       map[string]wireAgent{},
		panes:        map[string]wireAgent{},
		subConnected: make(chan struct{}, 8),
	}
	go f.serve()
	t.Cleanup(func() {
		_ = ln.Close()
		f.closeSubscribers()
	})
	return f
}

func (f *fakeHerdr) closeSubscribers() {
	f.mu.Lock()
	conns := f.subConns
	f.subConns = nil
	f.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

func (f *fakeHerdr) emit(ev map[string]any) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	b = append(b, '\n')
	f.mu.Lock()
	conns := append([]net.Conn{}, f.subConns...)
	f.mu.Unlock()
	for _, c := range conns {
		_, _ = c.Write(b)
	}
}

func (f *fakeHerdr) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handleConn(conn)
	}
}

func (f *fakeHerdr) handleConn(conn net.Conn) {
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		_ = conn.Close()
		return
	}
	var req struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		_ = conn.Close()
		return
	}
	writeResp := func(v any) {
		b, _ := json.Marshal(v)
		b = append(b, '\n')
		_, _ = conn.Write(b)
	}

	if req.Method == "events.subscribe" {
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "subscription_started"}})
		f.mu.Lock()
		f.subConns = append(f.subConns, conn)
		f.mu.Unlock()
		select {
		case f.subConnected <- struct{}{}:
		default:
		}
		// Keep connection open until peer or server closes it.
		_, _ = bufio.NewReader(conn).ReadByte()
		_ = conn.Close()
		return
	}
	defer conn.Close()

	switch req.Method {
	case "agent.list":
		f.mu.Lock()
		list := make([]wireAgent, 0, len(f.agents))
		for _, a := range f.agents {
			list = append(list, a)
		}
		f.mu.Unlock()
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "agent_list", "agents": list}})

	case "agent.get":
		var p struct {
			Target string `json:"target"`
		}
		_ = json.Unmarshal(req.Params, &p)
		f.mu.Lock()
		fail := f.getAgentErr
		ag, ok := f.agents[p.Target]
		f.mu.Unlock()
		if fail {
			writeResp(map[string]any{"id": req.ID, "error": map[string]any{"code": "internal_error", "message": "boom"}})
			return
		}
		if !ok {
			writeResp(map[string]any{"id": req.ID, "error": map[string]any{"code": "agent_not_found", "message": "missing"}})
			return
		}
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "agent_info", "agent": ag}})

	case "pane.get":
		var p struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		f.mu.Lock()
		pane, ok := f.panes[p.PaneID]
		f.mu.Unlock()
		if !ok {
			writeResp(map[string]any{"id": req.ID, "error": map[string]any{"code": "pane_not_found", "message": "missing"}})
			return
		}
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "pane_info", "pane": pane}})

	case "agent.read":
		var p map[string]any
		_ = json.Unmarshal(req.Params, &p)
		f.mu.Lock()
		f.lastRead = p
		text := f.readText
		f.mu.Unlock()
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "pane_read", "read": map[string]any{"text": text}}})

	case "agent.prompt":
		var p map[string]any
		_ = json.Unmarshal(req.Params, &p)
		f.mu.Lock()
		f.lastPrompt = p
		f.mu.Unlock()
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "agent_prompted"}})

	case "pane.close":
		var p struct {
			PaneID string `json:"pane_id"`
		}
		_ = json.Unmarshal(req.Params, &p)
		f.mu.Lock()
		_, ok := f.panes[p.PaneID]
		if ok {
			delete(f.panes, p.PaneID)
			delete(f.agents, p.PaneID)
			f.closedPanes = append(f.closedPanes, p.PaneID)
		}
		f.mu.Unlock()
		if !ok {
			writeResp(map[string]any{"id": req.ID, "error": map[string]any{"code": "pane_not_found", "message": "gone"}})
			return
		}
		writeResp(map[string]any{"id": req.ID, "result": map[string]any{"type": "ok"}})
	}
}

func TestStatusAndKindMapping(t *testing.T) {
	if MapStatus("blocked") != agent.Waiting {
		t.Fatal("blocked should map to Waiting")
	}
	if MapStatus("working") != agent.Working {
		t.Fatal("working should map to Working")
	}
	for _, s := range []string{"idle", "done", "unknown", ""} {
		if MapStatus(s) != agent.Idle {
			t.Fatalf("%q should map to Idle", s)
		}
	}
	for _, k := range []string{"claude", "codex", "pi", "agy"} {
		if _, ok := MapKind(k); !ok {
			t.Fatalf("expected %q to be supported", k)
		}
	}
	for _, k := range []string{"gemini", "cursor", ""} {
		if _, ok := MapKind(k); ok {
			t.Fatalf("expected %q to be filtered out", k)
		}
	}
	if !ValidPaneID("w1:p1") || ValidPaneID("-takeover") || ValidPaneID("w1;rm -rf /") || ValidPaneID("") {
		t.Fatal("ValidPaneID check failed")
	}
}

func TestClientRPCAndNotFoundHandling(t *testing.T) {
	srv := startFakeHerdr(t)
	srv.agents["w1:p2"] = wireAgent{PaneID: "w1:p2", TerminalID: "t2", Name: "agy-web", Agent: "agy", AgentStatus: "blocked", ForegroundCWD: "/work/term-web"}
	srv.agents["w1:p1"] = wireAgent{PaneID: "w1:p1", TerminalID: "t1", Name: "claude-api", Agent: "claude", AgentStatus: "working", CWD: "/work/api"}
	srv.agents["w1:p3"] = wireAgent{PaneID: "w1:p3", TerminalID: "t3", Name: "gem", Agent: "gemini", AgentStatus: "idle", CWD: "/work/gem"}
	srv.panes["w1:p1"] = srv.agents["w1:p1"]
	srv.panes["w1:p4"] = wireAgent{PaneID: "w1:p4", TerminalID: "t4", Agent: ""} // bare shell pane
	srv.readText = "\x1b[38;5;8mTry something\x1b[0m\n"

	c := NewClient("air", srv.sockPath)
	ctx := context.Background()

	list, err := c.ListAgents(ctx)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	if len(list) != 2 || list[0].PaneID != "w1:p1" || list[1].PaneID != "w1:p2" {
		t.Fatalf("expected 2 sorted Jun agents (gemini filtered), got %+v", list)
	}
	if list[1].Status != agent.Waiting || list[1].Title != "term-web" || list[1].TerminalID != "t2" {
		t.Fatalf("unexpected agent fields: %+v", list[1])
	}

	if _, ok, err := c.GetAgent(ctx, "w9:p9"); err != nil || ok {
		t.Fatalf("missing agent should return (zero, false, nil), got ok=%v err=%v", ok, err)
	}
	if _, ok, err := c.GetAgent(ctx, "w1:p3"); err != nil || ok {
		t.Fatalf("unsupported kind should return (zero, false, nil), got ok=%v err=%v", ok, err)
	}

	ps, err := c.GetPane(ctx, "w1:p4")
	if err != nil || !ps.Exists || ps.TerminalID != "t4" || ps.RawAgent != "" {
		t.Fatalf("bare shell GetPane = %+v, %v", ps, err)
	}
	psGone, err := c.GetPane(ctx, "w9:p9")
	if err != nil || psGone.Exists {
		t.Fatalf("gone GetPane = %+v, %v", psGone, err)
	}

	text, err := c.Read(ctx, "w1:p1", "visible", 30, "ansi", false)
	if err != nil || text != srv.readText {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if srv.lastRead["source"] != "visible" || srv.lastRead["format"] != "ansi" || srv.lastRead["strip_ansi"] != false {
		t.Fatalf("unexpected Read params: %+v", srv.lastRead)
	}

	if err := c.Prompt(ctx, "w1:p1", "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if srv.lastPrompt["target"] != "w1:p1" || srv.lastPrompt["text"] != "hello" {
		t.Fatalf("unexpected Prompt params: %+v", srv.lastPrompt)
	}

	if err := c.ClosePane(ctx, "w1:p4"); err != nil {
		t.Fatalf("ClosePane existing: %v", err)
	}
	if err := c.ClosePane(ctx, "w9:p9"); err != nil {
		t.Fatalf("ClosePane missing should succeed, got %v", err)
	}
}

func TestManagerSocketDirPermissionsAndEventSync(t *testing.T) {
	runtimeDir := t.TempDir()
	srv := startFakeHerdr(t)
	srv.agents["w1:p1"] = wireAgent{PaneID: "w1:p1", TerminalID: "t1", Name: "agy-web", Agent: "agy", AgentStatus: "idle", CWD: "/work/web"}

	updates := make(chan Snapshot, 16)
	mgr, err := NewManager(runtimeDir, []settings.Remote{{Name: "air", SSH: "newmac"}}, func(s Snapshot) {
		select {
		case updates <- s:
		default:
		}
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	info, err := os.Stat(filepath.Join(runtimeDir, "r"))
	if err != nil {
		t.Fatalf("stat sock dir: %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("sock dir mode = %o, want 0700", info.Mode().Perm())
	}

	// Point tunnel directly at the fake herdr socket to verify syncSocket end-to-end.
	tun := mgr.tunnels[0]
	tun.localSock = srv.sockPath
	tun.client = NewClient("air", srv.sockPath)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := tun.syncSocket(ctx, nil, &syncBuffer{})
		done <- err
	}()

	waitFor := func(desc string, pred func(Snapshot) bool) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			if pred(mgr.Snapshot()) {
				return
			}
			select {
			case <-updates:
			case <-deadline:
				t.Fatalf("timed out waiting for %s; last=%+v", desc, mgr.Snapshot())
			}
		}
	}

	waitFor("initial connected agent", func(s Snapshot) bool {
		return len(s.Machines) == 1 && s.Machines[0].State == StateConnected && len(s.Machines[0].Agents) == 1 && s.Machines[0].Agents[0].Status == agent.Idle
	})
	<-srv.subConnected

	// Status change event -> Waiting.
	srv.emit(map[string]any{
		"event": "pane.agent_status_changed",
		"data":  map[string]any{"pane_id": "w1:p1", "agent": "agy", "agent_status": "blocked"},
	})
	waitFor("status changed to Waiting", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 1 && s.Machines[0].Agents[0].Status == agent.Waiting
	})

	// pane.updated with PaneInfo.label and a new title refreshes renamed Agent.Name via GetAgent.
	srv.mu.Lock()
	renamed := srv.agents["w1:p1"]
	renamed.Name = "agy-renamed"
	renamed.Title = "new-title"
	srv.agents["w1:p1"] = renamed
	srv.mu.Unlock()
	srv.emit(map[string]any{
		"event": "pane_updated",
		"data":  map[string]any{"pane": map[string]any{"pane_id": "w1:p1", "agent": "agy", "label": "shell-label", "title": "  new-title  "}},
	})
	waitFor("pane.updated refreshes renamed Agent.Name and title via GetAgent", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 1 && s.Machines[0].Agents[0].Name == "agy-renamed" && s.Machines[0].Agents[0].Title == "new-title"
	})

	// pane.updated when GetAgent errors must keep patched event fields and NOT delete the row.
	srv.mu.Lock()
	srv.getAgentErr = true
	srv.mu.Unlock()
	srv.emit(map[string]any{
		"event": "pane_updated",
		"data":  map[string]any{"pane": map[string]any{"pane_id": "w1:p1", "agent": "agy", "title": "new-title", "agent_status": "working"}},
	})
	waitFor("pane.updated keeps patched status when GetAgent fails", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 1 && s.Machines[0].Agents[0].Status == agent.Working && s.Machines[0].Agents[0].Name == "agy-renamed"
	})
	srv.mu.Lock()
	srv.getAgentErr = false
	srv.mu.Unlock()

	// Status change event omitting "agent" means no agent (herdr skip_serializing_if=Option::is_none) -> row removed!
	srv.mu.Lock()
	delete(srv.agents, "w1:p1")
	srv.mu.Unlock()
	srv.emit(map[string]any{
		"event": "pane.agent_status_changed",
		"data":  map[string]any{"pane_id": "w1:p1", "agent_status": "idle"},
	})
	waitFor("agent removed when status_changed omits agent", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 0
	})

	// New agent detected -> fetched and resubscribed on a fresh Subscribe conn.
	srv.mu.Lock()
	srv.agents["w1:p2"] = wireAgent{PaneID: "w1:p2", TerminalID: "t2", Name: "claude-2", Agent: "claude", AgentStatus: "working", CWD: "/work/c2"}
	srv.mu.Unlock()
	srv.emit(map[string]any{
		"event": "pane_agent_detected",
		"data":  map[string]any{"pane_id": "w1:p2", "agent": "claude", "released": false},
	})
	waitFor("newly detected agent added", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 1 && s.Machines[0].Agents[0].PaneID == "w1:p2" && s.Machines[0].Agents[0].Kind == agent.Claude
	})
	// Wait for the resubscribed stream to attach before emitting pane_closed.
	select {
	case <-srv.subConnected:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for resubscribe after pane_agent_detected")
	}

	// Pane closed -> removed.
	srv.mu.Lock()
	delete(srv.agents, "w1:p2")
	srv.mu.Unlock()
	srv.emit(map[string]any{
		"event": "pane_closed",
		"data":  map[string]any{"pane_id": "w1:p2"},
	})
	waitFor("closed pane removed", func(s Snapshot) bool {
		return len(s.Machines[0].Agents) == 0
	})

	// Closing server subscriber stream terminates syncSocket cleanly.
	srv.closeSubscribers()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error when subscribe stream closes")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("syncSocket did not exit after server dropped subscribe conn")
	}
}

func TestStopProcessAfterEarlyExitDoesNotDeadlock(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "exit 1")
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pw := watchProcess(cmd)
	err := waitSocketReady(context.Background(), filepath.Join(t.TempDir(), "missing.sock"), pw, stderr)
	if err == nil {
		t.Fatal("expected error after process exited")
	}
	_ = sshErrOr(err, pw, stderr)
	stopped := make(chan struct{})
	go func() {
		stopProcess(cmd, pw)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stopProcess deadlocked after waitSocketReady observed process exit")
	}
}

func TestSyncSocketResubscribesForConnectWindowAgent(t *testing.T) {
	srv := startFakeHerdr(t)
	mgr, err := NewManager(t.TempDir(), []settings.Remote{{Name: "air", SSH: "newmac"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tun := mgr.tunnels[0]
	tun.localSock = srv.sockPath
	tun.client = NewClient("air", srv.sockPath)

	// Start with 0 agents; as soon as first subscribe arrives, inject w1:p1 so
	// onStarted's refreshed ListAgents discovers it and triggers a resubscribe.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _, _ = tun.syncSocket(ctx, nil, &syncBuffer{}) }()

	select {
	case <-srv.subConnected:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first subscribe")
	}
	srv.mu.Lock()
	srv.agents["w1:p1"] = wireAgent{PaneID: "w1:p1", TerminalID: "t1", Name: "late-agent", Agent: "claude", AgentStatus: "idle", CWD: "/work/late"}
	srv.mu.Unlock()

	// Also cover the case where onStarted already ran before injection by
	// emitting pane_agent_detected if a second subscribe hasn't arrived yet.
	select {
	case <-srv.subConnected:
	case <-time.After(200 * time.Millisecond):
		srv.emit(map[string]any{
			"event": "pane_agent_detected",
			"data":  map[string]any{"pane_id": "w1:p1", "agent": "claude", "released": false},
		})
		select {
		case <-srv.subConnected:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for resubscribe")
		}
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snap := mgr.Snapshot()
		if len(snap.Machines[0].Agents) == 1 && snap.Machines[0].Agents[0].PaneID == "w1:p1" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected late agent in snapshot, got %+v", mgr.Snapshot())
}

func TestStopProcessWithGrandchildHoldingStderrDoesNotHang(t *testing.T) {
	// Spawn a shell that forks a background sleep inheriting stderr, then sleeps.
	cmd := exec.Command("/bin/sh", "-c", "sleep 30 & exec sleep 30")
	cmd.WaitDelay = killGracePeriod
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pw := watchProcess(cmd)
	done := make(chan struct{})
	go func() {
		stopProcess(cmd, pw)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stopProcess hung while grandchild held stderr pipe")
	}
}

func TestTunnelRunWithFakeSSH(t *testing.T) {
	srv := startFakeHerdr(t)
	srv.agents["w1:p1"] = wireAgent{PaneID: "w1:p1", TerminalID: "t1", Name: "agy-air", Agent: "agy", AgentStatus: "idle", CWD: "/work/air"}

	binDir := t.TempDir()
	argsLog := filepath.Join(binDir, "ssh-args.log")
	dropOnce := filepath.Join(binDir, "drop-once")
	fakeSSH := filepath.Join(binDir, "ssh")
	script := `#!/bin/sh
echo "$@" >> "` + argsLog + `"
local_sock=""
prev=""
is_tunnel=0
for arg in "$@"; do
  if [ "$arg" = "-N" ]; then
    is_tunnel=1
  fi
  if [ "$prev" = "-L" ]; then
    local_sock="${arg%%:*}"
  fi
  prev="$arg"
done
if [ "$is_tunnel" = "0" ]; then
  printf '%s' "` + srv.sockPath + `"
  exit 0
fi
ln -sf "` + srv.sockPath + `" "$local_sock"
if [ ! -f "` + dropOnce + `" ]; then
  touch "` + dropOnce + `"
  # Stay up briefly until test removes drop-once marker or kills us.
  while [ -f "` + dropOnce + `" ]; do sleep 0.05; done
  exit 255
fi
trap 'exit 0' TERM INT
while true; do sleep 0.1; done
`
	if err := os.WriteFile(fakeSSH, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	runtimeDir, err := os.MkdirTemp("", "jr")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(runtimeDir)

	updates := make(chan Snapshot, 32)
	mgr, err := NewManager(runtimeDir, []settings.Remote{{Name: "air", SSH: "fakehost"}}, func(s Snapshot) {
		select {
		case updates <- s:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	mgr.Start(context.Background())
	defer mgr.Close()

	waitState := func(want ConnState, wantAgents int) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			s := mgr.Snapshot()
			if len(s.Machines) == 1 && s.Machines[0].State == want && len(s.Machines[0].Agents) == wantAgents {
				return
			}
			select {
			case <-updates:
			case <-deadline:
				t.Fatalf("timed out waiting for state=%d agents=%d; got %+v", want, wantAgents, mgr.Snapshot())
			}
		}
	}

	// 1. Initial probe + tunnel connects.
	waitState(StateConnected, 1)

	// Verify both probe and tunnel disabled SSH ControlMaster/ControlPath.
	rawArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(rawArgs)), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected probe + tunnel ssh invocations, got %q", string(rawArgs))
	}
	for _, line := range lines {
		if !strings.Contains(line, "-o ControlMaster=no -o ControlPath=none") {
			t.Fatalf("ssh call missing ControlMaster/ControlPath disable flags: %q", line)
		}
	}

	// 2. Simulate SSH tunnel drop -> transitions to StateOffline, then auto-reconnects to StateConnected.
	_ = os.Remove(dropOnce)
	waitState(StateOffline, 0)
	waitState(StateConnected, 1)

	// 3. Manager.Close() exits cleanly without hanging.
	closed := make(chan struct{})
	go func() {
		mgr.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Manager.Close() hung")
	}
}

func TestExtractRole(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "agy matching hook and role tokens",
			raw: `{
				"pane_id":"w1:p1","agent":"agy","name":"agy-term-web",
				"tokens":{"isbell_agent":"agy","isbell_session":"e7c1","isbell_role":"星锚","isbell_role_session":"e7c1"},
				"agent_session":{"agent":"agy","kind":"id","value":"e7c1"}
			}`,
			want: "星锚",
		},
		{
			name: "stale role after session change",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_agent":"claude","isbell_session":"s2","isbell_role":"Euler","isbell_role_session":"s1"}
			}`,
			want: "",
		},
		{
			name: "stale role left by another agent",
			raw: `{
				"pane_id":"w1:p1","agent":"codex",
				"tokens":{"isbell_agent":"pi","isbell_session":"s1","isbell_role":"Euler","isbell_role_session":"s1"},
				"agent_session":{"agent":"codex","kind":"id","value":"s1"}
			}`,
			want: "",
		},
		{
			name: "isbell_agent comparison is case-sensitive",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_agent":"CLAUDE","isbell_session":"s1","isbell_role":"Euler","isbell_role_session":"s1"}
			}`,
			want: "",
		},
		{
			name: "explicit empty isbell_agent does not default to claude",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_agent":"","isbell_session":"s1","isbell_role":"Euler","isbell_role_session":"s1"},
				"agent_session":{"agent":"claude","kind":"id","value":"s1"}
			}`,
			want: "",
		},
		{
			name: "legacy claude hook omits isbell_agent and falls back to agent_session id",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_role":"Euler","isbell_role_session":"c1"},
				"agent_session":{"agent":"claude","kind":"id","value":"c1"}
			}`,
			want: "Euler",
		},
		{
			name: "omitted isbell_agent does not match non-claude agent",
			raw: `{
				"pane_id":"w1:p1","agent":"agy",
				"tokens":{"isbell_role":"Euler","isbell_role_session":"a1"},
				"agent_session":{"agent":"agy","kind":"id","value":"a1"}
			}`,
			want: "",
		},
		{
			name: "pi falls back to agent_session path suffix after last underscore",
			raw: `{
				"pane_id":"w1:p2","agent":"pi",
				"tokens":{"isbell_agent":"pi","isbell_role":"Gauss","isbell_role_session":"p2"},
				"agent_session":{"agent":"pi","kind":"path","value":"/h/.pi/agent/sessions/--w--/2026-11-01T03-29-35-314Z_p2.jsonl"}
			}`,
			want: "Gauss",
		},
		{
			name: "path without underscore returns empty",
			raw: `{
				"pane_id":"w1:p2","agent":"pi",
				"tokens":{"isbell_agent":"pi","isbell_role":"Gauss","isbell_role_session":"plain"},
				"agent_session":{"agent":"pi","kind":"path","value":"/h/.pi/agent/sessions/plain.jsonl"}
			}`,
			want: "",
		},
		{
			name: "role name is preserved verbatim without trimming",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_agent":"claude","isbell_session":"s1","isbell_role":" Euler ","isbell_role_session":"s1"}
			}`,
			want: " Euler ",
		},
		{
			name: "empty role name returns empty",
			raw: `{
				"pane_id":"w1:p1","agent":"claude",
				"tokens":{"isbell_agent":"claude","isbell_session":"s1","isbell_role":"","isbell_role_session":"s1"}
			}`,
			want: "",
		},
		{
			name: "omitted tokens returns empty",
			raw:  `{"pane_id":"w1:p1","agent":"agy","name":"agy-term-web"}`,
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var w wireAgent
			if err := json.Unmarshal([]byte(tc.raw), &w); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			ag, ok := w.toAgent("air")
			if !ok {
				t.Fatalf("toAgent failed for %+v", w)
			}
			if ag.Role != tc.want {
				t.Fatalf("Role = %q, want %q", ag.Role, tc.want)
			}
		})
	}
}
