package app

import (
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/tool"
)

func TestStopGracefullyExitsIdleAgentReleasesRoleAndEndsShell(t *testing.T) {
	for kind, want := range map[agent.Kind]string{
		agent.Claude: "/exit",
		agent.Agy:    "/exit",
		agent.Codex:  "/quit",
		agent.Pi:     "/quit",
	} {
		if got := agent.ExitCommand(kind); got != want {
			t.Fatalf("ExitCommand(%q) = %q, want %q", kind, got, want)
		}
	}

	a, tt := testApp(t)
	tt.Frame()
	_, target, _ := testTerminals(t, a)
	shellOf(t, target)

	a.agents[target.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	a.names[target.ID] = "Euler"
	a.roles = roles.Take(a.roles, "Euler", roles.Session{Agent: "claude", ID: "sess-euler", Dir: "/tmp"})
	a.roles = roles.SetOpen(a.roles, "Euler", true)

	var mu sync.Mutex
	onUI := func(fn func()) bool {
		mu.Lock()
		defer mu.Unlock()
		fn()
		return true
	}

	done := make(chan tool.Response, 1)
	name := "euler"
	go func() {
		done <- a.handleStop(make(chan struct{}), onUI, tool.Request{Op: tool.OpStop, Name: &name}, nil)
	}()

	// Wait for /exit to reach the terminal, then simulate pollAgents seeing the
	// agent leave the foreground while the shell is still alive.
	eventually(t, "/exit sent to agent", func() bool { return strings.Contains(target.Terminal.Text(), "/exit") })
	mu.Lock()
	next := maps.Clone(a.agents)
	delete(next, target.ID)
	a.releaseRoles(next)
	a.agents = next
	mu.Unlock()

	resp := <-done
	if resp.Error != "" || resp.Message != "" {
		t.Fatalf("handleStop: %+v", resp)
	}
	r, ok := a.roles.Named("Euler")
	if !ok || r.Open {
		t.Fatalf("role after stop = %+v (ok=%v), want Open=false", r, ok)
	}
	if !target.Exited() || a.terminals.Get(target.ID) != nil {
		t.Fatalf("shell left running after stop: exited=%v inStore=%v", target.Exited(), a.terminals.Get(target.ID) != nil)
	}
	if a.stopping[target.ID] {
		t.Fatal("stopping flag not cleared")
	}
}

func TestStopRefusesBusyWaitingDraftHeldLoopAndUnknown(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	_, target, loopTerm := testTerminals(t, a)
	shellOf(t, target)
	shellOf(t, loopTerm)

	a.loops[loopTerm.ID] = loop{every: time.Minute, command: "echo hi", project: "Jun", dir: "/tmp"}
	a.roles = roles.Take(a.roles, "大禹", roles.Session{Agent: "claude", ID: "sess-offline", Dir: "/tmp"})

	checkRefused := func(req tool.Request, want string) {
		t.Helper()
		_, _, _, err := a.startStop(req, nil)
		if err == nil || err.Error() != want {
			t.Fatalf("startStop(%+v) = %v, want %q", req, err, want)
		}
	}

	// Loop refused.
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(loopTerm.ID)},
		fmt.Sprintf("terminal %d is a loop; use loop cancel %d", loopTerm.ID, loopTerm.ID))

	// Offline role and unknown name refused.
	offline, ghost := "大禹", "Ghost"
	checkRefused(tool.Request{Op: tool.OpStop, Name: &offline}, "大禹 is not running in any terminal")
	checkRefused(tool.Request{Op: tool.OpStop, Name: &ghost}, `no running terminal named "Ghost"`)

	// Working and waiting refused, and stopping your own agent is explicitly refused.
	a.agents[target.ID] = agentInfo{Kind: agent.Claude, Status: agent.Working}
	if _, _, _, err := a.startStop(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)}, shellOf(t, target)); err == nil || err.Error() != "cannot stop your own agent; ask another terminal to stop it once idle" {
		t.Fatalf("self-stop agent: %v", err)
	}
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)},
		fmt.Sprintf("terminal %d is working; wait until it is idle", target.ID))

	a.agents[target.ID] = agentInfo{Kind: agent.Claude, Status: agent.Waiting}
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)},
		fmt.Sprintf("terminal %d is waiting for the user", target.ID))

	// Draft in input box refused.
	a.agents[target.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	target.Terminal.Feed([]byte("\x1b[2J\x1b[H⏺ Done.\r\n──────\r\n❯ half typed\r\n──────\r\n"))
	eventually(t, "draft shown", func() bool { return strings.Contains(target.Terminal.Text(), "half typed") })
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)},
		fmt.Sprintf("terminal %d has text in its input", target.ID))

	// Clear draft; heldSends refused.
	target.Terminal.Feed([]byte("\x1b[2J\x1b[H⏺ Done.\r\n──────\r\n❯ \r\n──────\r\n"))
	eventually(t, "draft cleared", func() bool { return !a.hasDraft(target) })
	a.heldSends[target.ID] = []string{"queued"}
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)},
		fmt.Sprintf("terminal %d has messages waiting to be sent", target.ID))
	delete(a.heldSends, target.ID)

	// Already stopping refused.
	a.stopping[target.ID] = true
	checkRefused(tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)},
		fmt.Sprintf("terminal %d is already stopping", target.ID))
	delete(a.stopping, target.ID)

	if strings.Contains(target.Terminal.Text(), "/exit") {
		t.Fatal("refused stop wrote /exit to terminal")
	}
}

func TestStopEndsPureShellDirectly(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	_, shell, _ := testTerminals(t, a)
	shellOf(t, shell)

	resp := a.handleStop(make(chan struct{}), func(fn func()) bool { fn(); return true },
		tool.Request{Op: tool.OpStop, Terminal: uint64(shell.ID)}, nil)
	if resp.Error != "" {
		t.Fatalf("stop pure shell: %+v", resp)
	}
	if !shell.Exited() || a.terminals.Get(shell.ID) != nil {
		t.Fatalf("pure shell not ended: exited=%v inStore=%v", shell.Exited(), a.terminals.Get(shell.ID) != nil)
	}
}

func TestStopTimeoutDoesNotForceKill(t *testing.T) {
	origAgent, origPoll := stopAgentTimeout, stopPollInterval
	stopAgentTimeout, stopPollInterval = 120*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { stopAgentTimeout, stopPollInterval = origAgent, origPoll })

	a, tt := testApp(t)
	tt.Frame()
	_, target, _ := testTerminals(t, a)
	shellOf(t, target)
	a.agents[target.ID] = agentInfo{Kind: agent.Pi, Status: agent.Idle}

	resp := a.handleStop(make(chan struct{}), func(fn func()) bool { fn(); return true },
		tool.Request{Op: tool.OpStop, Terminal: uint64(target.ID)}, nil)
	want := fmt.Sprintf("agent in terminal %d did not exit within %s; check its screen", target.ID, stopAgentTimeout)
	if resp.Error != want {
		t.Fatalf("timeout resp = %+v, want %q", resp, want)
	}
	if target.Exited() {
		t.Fatal("timed-out stop force-killed the terminal")
	}
	if a.stopping[target.ID] {
		t.Fatal("stopping flag left set after timeout")
	}
	if !strings.Contains(target.Terminal.Text(), "/quit") {
		t.Fatalf("Pi did not receive /quit:\n%s", target.Terminal.Text())
	}
}
