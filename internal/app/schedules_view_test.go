package app

import (
	"slices"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
	"github.com/egoist/mygo/ui"
)

func TestParseLoopState(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		ok      bool
		running bool
		hasExit bool
		code    int
	}{
		{"first run", "running 1700000000 0 -1\n", true, true, false, -1},
		{"running after ok", "running 1700000060 1700000005 0\n", true, true, true, 0},
		{"done ok", "done 1700000000 1700000005 0\n", true, false, true, 0},
		{"done failed", "done 1700000000 1700000005 2\n", true, false, true, 2},
		{"done without exit", "done 1700000000 0 -1\n", false, false, false, 0},
		{"bad kind", "sleeping 1700000000 1700000005 0\n", false, false, false, 0},
		{"short line", "done 1700000000\n", false, false, false, 0},
		{"negative code", "done 1700000000 1700000005 -2\n", false, false, false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ok := parseLoopState([]byte(tc.in))
			if ok != tc.ok {
				t.Fatalf("ok=%v, want %v (%+v)", ok, tc.ok, st)
			}
			if !ok {
				return
			}
			if st.running != tc.running || st.hasExit != tc.hasExit || st.exitCode != tc.code {
				t.Fatalf("got %+v, want running=%v hasExit=%v code=%d", st, tc.running, tc.hasExit, tc.code)
			}
		})
	}
}

func schedulesApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt := testApp(t)
	a.state.GlobalVisible = true
	for _, k := range []layout.ViewKind{layout.ViewAgents, layout.ViewTasks, layout.ViewMessages} {
		a.globalOf(k).Show = false
	}
	a.globalOf(layout.ViewSchedules).Show = true
	a.state.Global.Active = a.globalOf(layout.ViewSchedules).ID
	tt.Frame()
	return a, tt
}

func TestSchedulesViewEmptyAndToggle(t *testing.T) {
	a, tt := testApp(t)
	if a.globalOf(layout.ViewSchedules).Show {
		t.Fatal("Schedules should start hidden")
	}
	// Toggle Schedules shows Global and the view.
	commands := a.commands()
	i := slices.IndexFunc(commands, func(p paletteItem) bool { return p.title == "Toggle Schedules" })
	if i < 0 {
		t.Fatal("Toggle Schedules missing from command palette")
	}
	commands[i].run()
	tt.Frame()
	if !a.state.GlobalVisible || !a.globalOf(layout.ViewSchedules).Show {
		t.Fatal("Toggle Schedules did not show Schedules")
	}
	if !tt.HasText("No loops or timers.") {
		t.Fatalf("empty state missing: %v", tt.Texts())
	}
}

func TestSchedulesViewOrdersLoopsAndTimersAndPeeks(t *testing.T) {
	a, tt := schedulesApp(t)
	dir := a.state.CurrentProject().CWD

	// Create three background terminals (no tabs): two loops and one agent with a timer.
	okLoop, err := a.terminals.Create("Jun", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	failLoop, err := a.terminals.Create("Jun", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	agentSess, err := a.terminals.Create("Jun", dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	a.loops[okLoop.ID] = loop{every: time.Minute, command: "echo ok", project: "Jun", dir: dir}
	a.loopStates[okLoop.ID] = loopState{
		startedAt: now.Add(-20 * time.Second),
		endedAt:   now.Add(-15 * time.Second),
		hasExit:   true,
		exitCode:  0,
	}
	a.loops[failLoop.ID] = loop{every: 10 * time.Minute, command: "bash probe.sh", project: "Jun", dir: dir}
	a.loopStates[failLoop.ID] = loopState{
		startedAt: now.Add(-2 * time.Minute),
		endedAt:   now.Add(-time.Minute),
		hasExit:   true,
		exitCode:  2,
	}
	a.agents[agentSess.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	a.names[agentSess.ID] = "拉格朗日"
	a.timers[agentSess.ID] = agentTimer{
		every:     30 * time.Minute,
		next:      now.Add(15 * time.Minute),
		lastFired: now.Add(-15 * time.Minute),
		text:      "巡检状态",
	}

	// Failed loop sorts before healthy loop; timers come in the second section.
	rows := a.scheduleRows(now)
	var itemIDs []terminal.ID
	for _, r := range rows {
		if r.heading == "" {
			itemIDs = append(itemIDs, r.terminal)
		}
	}
	want := []terminal.ID{failLoop.ID, okLoop.ID, agentSess.ID}
	if !slices.Equal(itemIDs, want) {
		t.Fatalf("row order %v, want %v", itemIDs, want)
	}

	tt.Frame()
	for _, wantText := range []string{"Loops 2", "Timers 1", "bash probe.sh", "exit 2", "echo ok", "exit 0", "拉格朗日", "巡检状态"} {
		if !tt.HasText(wantText) {
			t.Fatalf("Schedules view missing %q in %v", wantText, tt.Texts())
		}
	}

	// Clicking a loop opens the Peek drawer and keeps it open across frames.
	if err := tt.Click("bash probe.sh"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.peek.id != failLoop.ID {
		t.Fatalf("clicking loop peeked %d, want %d", a.peek.id, failLoop.ID)
	}
	if !tt.HasText("Esc → terminal") || !tt.HasText("Jun · loop 10m") {
		t.Fatalf("loop peek heading missing expected labels: %v", tt.Texts())
	}

	// Clicking the same loop row again closes the peek.
	if err := tt.Click("bash probe.sh"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 {
		t.Fatalf("clicking peeked loop again kept peek %d", a.peek.id)
	}

	// Clicking a timer row peeks that agent's terminal.
	if err := tt.Click("拉格朗日"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != agentSess.ID {
		t.Fatalf("clicking timer peeked %d, want %d", a.peek.id, agentSess.ID)
	}

	// ⌘-clicking a loop opens its terminal in a tab.
	if err := tt.ClickWith(clickMod, "echo ok"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.terminalOnScreen(okLoop.ID) || a.peek.id != 0 {
		t.Fatalf("⌘-click did not reveal loop tab (onScreen=%v, peek=%d)", a.terminalOnScreen(okLoop.ID), a.peek.id)
	}

	// Clicking a timer whose agent exited back to the shell reveals its tab instead of a stale peek.
	delete(a.agents, agentSess.ID)
	tt.Frame()
	if err := tt.Click("拉格朗日"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.terminalOnScreen(agentSess.ID) || a.peek.id != 0 {
		t.Fatalf("clicking non-agent timer did not reveal tab (onScreen=%v, peek=%d)", a.terminalOnScreen(agentSess.ID), a.peek.id)
	}
}
