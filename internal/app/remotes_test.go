package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/settings"
)

func TestRemoteAgentsViewMultiMachineAndOfflineLine(t *testing.T) {
	a, tt, _ := agentsApp(t)
	// Clear local agents to verify remote-only display does not hit "No agents running".
	clear(a.agents)
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{
			{
				Config: settings.Remote{Name: "air", SSH: "newmac"},
				State:  remote.StateConnected,
				Agents: []remote.Agent{
					{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Name: "agy-term-web", Title: "term-web", CWD: "/work/term-web", Kind: agent.Agy, Status: agent.Waiting},
				},
			},
			{
				Config: settings.Remote{Name: "mini", SSH: "mini-host"},
				State:  remote.StateConnected,
				Agents: []remote.Agent{
					{Machine: "mini", PaneID: "w1:p2", TerminalID: "t2", Name: "欧拉", Title: "api-srv", CWD: "/work/api-srv", Kind: agent.Claude, Status: agent.Working},
				},
			},
			{
				Config:    settings.Remote{Name: "gpu", SSH: "gpu-host"},
				State:     remote.StateOffline,
				LastError: "Connection timed out",
			},
		},
	})
	tt.Frame()
	tt.Frame()

	texts := tt.Texts()
	for _, want := range []string{"All 2", "Waiting 1", "Working 1", "air 1", "mini 1", "gpu offline", "agy-term-web", "air · w1:p1 · term-web · Agy", "欧拉", "mini · w1:p2 · api-srv · Claude"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("missing %q in rendered texts: %v", want, texts)
		}
	}
	if slices.Contains(texts, "No agents running") {
		t.Fatalf("remote-only view erroneously showed empty state: %v", texts)
	}

	// Add a local Waiting agent with the same name "欧拉" and verify local comes before remote within Waiting.
	localSessions := a.terminals.All()
	if len(localSessions) == 0 {
		t.Fatal("expected at least one local session from agentsApp")
	}
	local := localSessions[0]
	a.agents[local.ID] = agentInfo{Kind: agent.Claude, Status: agent.Waiting}
	a.names[local.ID] = "欧拉"

	groups := a.agentDisplayGroups()
	if len(groups) != 3 {
		t.Fatalf("got %d display groups, want 3", len(groups))
	}
	if groups[0][0].Session == nil || groups[0][0].Session.ID != local.ID {
		t.Fatalf("expected local Waiting agent first, got %+v", groups[0][0])
	}
	if groups[1][0].Remote == nil || groups[1][0].Remote.Machine != "air" {
		t.Fatalf("expected remote Waiting agent second, got %+v", groups[1][0])
	}
	if groups[2][0].Remote == nil || groups[2][0].Remote.Machine != "mini" {
		t.Fatalf("expected remote Working agent third, got %+v", groups[2][0])
	}
}

func TestRemoteAttachReuseUnbindAndDropStalePeek(t *testing.T) {
	origCmd := remoteAttachCommand
	remoteAttachCommand = func(_, _ string) []string { return []string{"/bin/sh", "-c", "sleep 30"} }
	t.Cleanup(func() { remoteAttachCommand = origCmd })

	a, tt, _ := agentsApp(t)
	clear(a.agents)
	key := remoteKey{Machine: "air", PaneID: "w1:p1"}
	snapWith := func(state remote.ConnState, tid string) remote.Snapshot {
		m := remote.MachineSnapshot{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  state,
		}
		if state == remote.StateConnected {
			m.Agents = []remote.Agent{
				{Machine: "air", PaneID: "w1:p1", TerminalID: tid, Name: "agy-term-web", Title: "term-web", CWD: "/work/term-web", Kind: agent.Agy, Status: agent.Waiting},
			}
		}
		return remote.Snapshot{Machines: []remote.MachineSnapshot{m}}
	}
	a.applyRemoteSnapshot(snapWith(remote.StateConnected, "term_aaa"))

	// First Peek attaches a local terminal and stays open across frames (dropStalePeek must not close it).
	a.peekRemote(key)
	id1 := a.remoteAttach[key].LocalID
	if id1 == 0 || a.peek.id != id1 {
		t.Fatalf("peekRemote did not attach and peek: binding=%+v peek=%d", a.remoteAttach[key], a.peek.id)
	}
	tt.Frame()
	tt.Frame()
	if a.peek.id != id1 {
		t.Fatalf("dropStalePeek closed active remote Peek (peek=%d, want %d)", a.peek.id, id1)
	}
	texts := tt.Texts()
	if !slices.Contains(texts, "w1:p1") || !slices.Contains(texts, "agy-term-web") {
		t.Fatalf("remote Peek header missing expected texts: %v", texts)
	}

	// Second attach reuses the exact same local terminal ID.
	idReuse, err := a.attachRemoteAgent(key)
	if err != nil || idReuse != id1 {
		t.Fatalf("attachRemoteAgent did not reuse %d: got %d, %v", id1, idReuse, err)
	}

	// Wait until the local attach shell writes its PID report so endShell can signal it.
	s1 := a.terminals.Get(id1)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := s1.ShellPID(); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// herdr restart reuses pane_id w1:p1 with a new TerminalID -> must drop old attach and terminate it.
	a.applyRemoteSnapshot(snapWith(remote.StateConnected, "term_bbb"))
	if _, ok := a.remoteAttach[key]; ok {
		t.Fatal("stale binding survived TerminalID change")
	}
	if a.peek.id != 0 {
		t.Fatalf("Peek stayed open after TerminalID change: %d", a.peek.id)
	}
	waitExited(t, s1)
	a.reapExitedTerminals(0)

	// Re-attaching creates a fresh local terminal bound to term_bbb.
	a.peekRemote(key)
	id2 := a.remoteAttach[key].LocalID
	if id2 == 0 || id2 == id1 || a.remoteAttach[key].TerminalID != "term_bbb" {
		t.Fatalf("re-attach after TerminalID change got %+v (old=%d)", a.remoteAttach[key], id1)
	}
	s2 := a.terminals.Get(id2)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := s2.ShellPID(); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Machine going offline drops binding, closes Peek, and ends local attach terminal (no orphan on reconnect).
	a.applyRemoteSnapshot(snapWith(remote.StateOffline, ""))
	if len(a.remoteAttach) != 0 || len(a.attachRemote) != 0 || a.peek.id != 0 {
		t.Fatalf("offline did not clean bindings/peek: remoteAttach=%+v attachRemote=%+v peek=%d", a.remoteAttach, a.attachRemote, a.peek.id)
	}
	waitExited(t, s2)
	a.reapExitedTerminals(0)

	// Verify natural local attach exit cleans bindings via reapExitedTerminals while remote agent stays online.
	remoteAttachCommand = func(_, _ string) []string { return []string{"/bin/sh", "-c", "exit 0"} }
	a.applyRemoteSnapshot(snapWith(remote.StateConnected, "term_ccc"))
	a.peekRemote(key)
	id3 := a.remoteAttach[key].LocalID
	if id3 == 0 {
		t.Fatal("expected local attach terminal for term_ccc")
	}
	waitExited(t, a.terminals.Get(id3))
	a.reapExitedTerminals(0)
	if len(a.remoteAttach) != 0 || len(a.attachRemote) != 0 || a.peek.id != 0 {
		t.Fatalf("natural exit did not unbind: remoteAttach=%+v attachRemote=%+v peek=%d", a.remoteAttach, a.attachRemote, a.peek.id)
	}
	if _, _, ok := a.remoteAgentByKey(key); !ok {
		t.Fatal("remote agent should remain listed after local attach exits")
	}

	// Verify real attach argv uses POSIX /bin/sh -c without outer-shell export.
	argv := remoteAttachArgv("newmac", "w1:p1")
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "/bin/sh -c") || strings.Contains(joined, "export PATH") || !strings.Contains(joined, "-- newmac") {
		t.Fatalf("unexpected attach argv: %q", joined)
	}
}

func waitExited(t *testing.T, s interface{ Exited() bool }) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s.Exited() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for local attach terminal to exit")
}

func TestRemoteDropAttachFallbackAndSelfHealing(t *testing.T) {
	origCmd := remoteAttachCommand
	remoteAttachCommand = func(_, _ string) []string { return []string{"/bin/sh", "-c", "sleep 30"} }
	t.Cleanup(func() { remoteAttachCommand = origCmd })

	a, _, _ := agentsApp(t)
	clear(a.agents)
	key := remoteKey{Machine: "air", PaneID: "w1:p1"}
	ag := remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "term_1", Name: "agy-web", Title: "web", CWD: "/work/web", Kind: agent.Agy, Status: agent.Idle}
	onlineSnap := remote.Snapshot{
		Machines: []remote.MachineSnapshot{{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  remote.StateConnected,
			Agents: []remote.Agent{ag},
		}},
	}
	a.applyRemoteSnapshot(onlineSnap)

	// Open in a tab so a.bindings holds a view for the attach terminal, then
	// simulate immediate dropAttach before PID is reported (by calling dropAttach
	// right away, or forcing endShell fallback on a fresh session).
	a.revealRemote(key)
	id1 := a.remoteAttach[key].LocalID
	if id1 == 0 {
		t.Fatal("expected attach terminal")
	}
	// Trigger offline drop; whether endShell succeeds or falls back to terminals.Close,
	// bindings and peek must be clean and session must not linger as an orphan.
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  remote.StateOffline,
		}},
	})
	if len(a.remoteAttach) != 0 || len(a.attachRemote) != 0 {
		t.Fatalf("bindings not cleared on offline: %+v %+v", a.remoteAttach, a.attachRemote)
	}
	if s := a.terminals.Get(id1); s != nil {
		waitExited(t, s)
		a.reapExitedTerminals(0)
	}
	for _, bound := range a.bindings {
		if bound == id1 {
			t.Fatalf("stale view binding left for dropped attach terminal %d", id1)
		}
	}

	// Self-healing in itemLocalID when a session is closed directly via a.terminals.Close
	// (e.g. deleting a perspective or removing a project).
	a.applyRemoteSnapshot(onlineSnap)
	a.peekRemote(key)
	id2 := a.remoteAttach[key].LocalID
	if id2 == 0 {
		t.Fatal("expected second attach terminal")
	}
	if err := a.terminals.Close(id2); err != nil {
		t.Fatal(err)
	}
	if got := a.itemLocalID(agentRowItem{Remote: &ag}); got != 0 {
		t.Fatalf("itemLocalID returned %d for closed attach terminal, want 0", got)
	}

	// stopRemotes clears a.remoteMgr so late callbacks cannot overwrite state.
	mgr, err := remote.NewManager(t.TempDir(), []settings.Remote{
		{Name: "air", SSH: "newmac"},
		{Name: "mini", SSH: "mini-host"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.remoteMgr = mgr
	a.applyRemoteSnapshot(onlineSnap)
	a.stopRemotes()
	if a.remoteMgr != nil {
		t.Fatal("stopRemotes did not clear a.remoteMgr")
	}
	// Simulate a late callback queued before stopRemotes: guard drops it and preserves snapshot.
	if a.remoteMgr == mgr {
		a.applyRemoteSnapshot(mgr.Snapshot())
	}
	if len(a.remoteSnap.Machines) != 1 || a.remoteSnap.Machines[0].State != remote.StateConnected {
		t.Fatalf("late callback after stopRemotes unexpectedly mutated snapshot: %+v", a.remoteSnap)
	}

	// Pulling fresh mgr.Snapshot() inside queued UI updates converges across concurrent machines
	// even when callbacks arrive out of order.
	a.remoteMgr = mgr
	var queue []func()
	enqueue := func() {
		queue = append(queue, func() {
			if a.remoteMgr == mgr {
				a.applyRemoteSnapshot(mgr.Snapshot())
			}
		})
	}
	enqueue() // machine 1 fires
	enqueue() // machine 2 fires
	for i := len(queue) - 1; i >= 0; i-- {
		queue[i]()
	}
	if len(a.remoteSnap.Machines) != 2 || a.remoteSnap.Machines[0].Config.Name != "air" || a.remoteSnap.Machines[1].Config.Name != "mini" {
		t.Fatalf("out-of-order UI callbacks did not converge to latest mgr.Snapshot(): %+v", a.remoteSnap)
	}
	a.stopRemotes()
}
