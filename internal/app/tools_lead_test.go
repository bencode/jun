package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

func TestLeadsFromRunAndJoinLastWhileTheLeadRuns(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	lead, worker, shell := testTerminals(t, a)
	brain := t.TempDir()
	if err := a.state.AddProject("Brain", brain); err != nil {
		t.Fatal(err)
	}
	a.agents[lead.ID] = agentInfo{agent.Claude, agent.Working}
	listed := func(id terminal.ID) tool.Terminal {
		t.Helper()
		for _, terminal := range a.toolTerminals(nil, 0) {
			if terminal.ID == uint64(id) {
				return terminal
			}
		}
		t.Fatalf("terminal %d not listed", id)
		return tool.Terminal{}
	}

	// An agent's run leads the terminal, in the project asked for, in its
	// directory; a shell's leads none.
	ran, err := a.toolRun(tool.Request{Op: tool.OpRun, Command: "true", Project: "brain"}, shellOf(t, lead))
	if err != nil {
		t.Fatal(err)
	}
	if s := a.terminals.Get(ran); s.ProjectName != "Brain" || s.CWD != brain || listed(ran).Lead != uint64(lead.ID) {
		t.Fatalf("run by an agent: project %s, dir %s, %+v", s.ProjectName, s.CWD, listed(ran))
	}
	plain, err := a.toolRun(tool.Request{Op: tool.OpRun, Command: "true", Dir: brain}, shellOf(t, shell))
	if err != nil || listed(plain).Lead != 0 || a.terminals.Get(plain).ProjectName != "Jun" {
		t.Fatalf("run by a shell: %v, %+v", err, listed(plain))
	}
	if _, err := a.toolRun(tool.Request{Op: tool.OpRun, Command: "true", Project: "Nowhere"}, shellOf(t, lead)); err == nil {
		t.Fatal("run in no project was taken")
	}
	a.agents[ran] = agentInfo{agent.Codex, agent.Waiting}
	if got := a.agentEvents()[ran].Lead; got != uint64(lead.ID) {
		t.Fatalf("watch tells lead %d", got)
	}
	if label := a.agentLabel(a.terminals.Get(ran)); !strings.Contains(label, fmt.Sprintf("#%d", lead.ID)) {
		t.Fatalf("the agent's label names no lead: %q", label)
	}

	join := func(from *terminal.Session, to terminal.ID) error {
		return a.toolJoin(tool.Request{Op: tool.OpJoin, Terminal: uint64(to)}, shellOf(t, from))
	}
	for _, refused := range []struct {
		from *terminal.Session
		to   terminal.ID
		want string
	}{
		{worker, shell.ID, fmt.Sprintf("terminal %d runs no agent", shell.ID)},
		{lead, lead.ID, "a terminal cannot join itself"},
		{lead, ran, fmt.Sprintf("terminal %d is led by terminal %d", ran, lead.ID)},
	} {
		if err := join(refused.from, refused.to); err == nil || err.Error() != refused.want {
			t.Fatalf("join %d from %d: %v, want %q", refused.to, refused.from.ID, err, refused.want)
		}
	}
	// A join takes the place of the lead before; leave drops it.
	if err := join(worker, lead.ID); err != nil || listed(worker.ID).Lead != uint64(lead.ID) {
		t.Fatalf("join: %v, %+v", err, listed(worker.ID))
	}
	if err := join(worker, ran); err != nil || listed(worker.ID).Lead != uint64(ran) {
		t.Fatalf("join another: %v, %+v", err, listed(worker.ID))
	}
	if err := a.toolLeave(tool.Request{Op: tool.OpLeave}, shellOf(t, worker)); err != nil || listed(worker.ID).Lead != 0 {
		t.Fatalf("leave: %v, %+v", err, listed(worker.ID))
	}

	// A lead whose terminal ends leads nothing, those it led none either.
	if err := join(worker, ran); err != nil {
		t.Fatal(err)
	}
	lead.Terminal.Send([]byte("exit\n"))
	eventually(t, "the lead's shell to exit", lead.Exited)
	if a.lead(ran) != 0 || a.lead(worker.ID) != ran {
		t.Fatalf("after the lead ended: %d led by %d, %d by %d", ran, a.lead(ran), worker.ID, a.lead(worker.ID))
	}
	a.reapExitedTerminals(0)
	if _, ok := a.leads[ran]; ok {
		t.Fatal("a lead that ended is kept")
	}
}

func TestNamingAnotherTerminalARoleRestoresItsLead(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	sessions := tool.Sessions{Claude: tool.AgentSession{ID: "s1"}, Codex: tool.AgentSession{ID: "s2"},
		Pi: tool.AgentSession{ID: "s3", Path: "/p/s3.jsonl"}}
	run := func() (*app, []*terminal.Session) {
		a, _, ts := agentsApp(t)
		a.restoreRoles(config)
		return a, ts
	}
	update := func(a *app, by, s *terminal.Session, req tool.Request) error {
		req.Op, req.Terminal, req.Sessions = tool.OpUpdateTerminal, uint64(s.ID), sessions
		return a.toolUpdateTerminal(req, shellOf(t, by))
	}
	name := func(a *app, by, s *terminal.Session, name string) error {
		return update(a, by, s, tool.Request{Name: &name})
	}
	role := func(a *app, name string) tool.Role {
		t.Helper()
		list, err := a.toolRoles(tool.Request{Op: tool.OpRoles, Name: &name, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		return list[0]
	}

	// The roles, as their agents name themselves: 狄仁杰 reports to 福尔摩斯,
	// 宋慈 to none.
	a, ts := run()
	holmes, di, song := ts[0], ts[1], ts[2]
	for s, n := range map[*terminal.Session]string{holmes: "福尔摩斯", di: "狄仁杰", song: "宋慈"} {
		if err := name(a, s, s, n); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.toolJoin(tool.Request{Op: tool.OpJoin, Terminal: uint64(holmes.ID)}, shellOf(t, di)); err != nil {
		t.Fatal(err)
	}

	// Jun again: whoever brings them back names them, and each is led as
	// its role is, in place of the terminal that ran it.
	a, ts = run()
	holmes, di, song = ts[0], ts[1], ts[2]
	if err := name(a, holmes, holmes, "福尔摩斯"); err != nil {
		t.Fatal(err)
	}
	a.leads[di.ID], a.leads[song.ID] = song.ID, holmes.ID
	if err := name(a, song, di, "狄仁杰"); err != nil {
		t.Fatal(err)
	}
	if err := name(a, holmes, song, "宋慈"); err != nil {
		t.Fatal(err)
	}
	if r := role(a, "狄仁杰"); a.lead(di.ID) != holmes.ID || !r.Open || r.Terminal != uint64(di.ID) || r.Lead != "福尔摩斯" {
		t.Fatalf("狄仁杰 led by %d: %+v", a.lead(di.ID), r)
	}
	if r := role(a, "宋慈"); a.lead(song.ID) != 0 || !r.Open || r.Lead != "" {
		t.Fatalf("宋慈 led by %d: %+v", a.lead(song.ID), r)
	}

	// --lead and --no-lead change another's lead, and its role's.
	if err := update(a, holmes, song, tool.Request{Lead: uint64(di.ID)}); err != nil {
		t.Fatal(err)
	}
	if r := role(a, "宋慈"); a.lead(song.ID) != di.ID || r.Lead != "狄仁杰" {
		t.Fatalf("--lead: led by %d, %+v", a.lead(song.ID), r)
	}
	if err := update(a, holmes, song, tool.Request{NoLead: true}); err != nil {
		t.Fatal(err)
	}
	if r := role(a, "宋慈"); a.lead(song.ID) != 0 || r.Lead != "" {
		t.Fatalf("--no-lead: led by %d, %+v", a.lead(song.ID), r)
	}

	// A role's name goes to an agent, and to no terminal another holds.
	delete(a.agents, song.ID)
	if err := name(a, holmes, song, "宋慈"); err == nil || !strings.Contains(err.Error(), "runs no agent") {
		t.Fatalf("a role's name to a shell: %v", err)
	}
	if err := name(a, holmes, di, "宋慈"); err == nil || !strings.Contains(err.Error(), "is terminal") {
		t.Fatalf("a name another holds: %v", err)
	}
}
