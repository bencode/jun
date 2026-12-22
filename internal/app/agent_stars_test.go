package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/settings"
	"github.com/bencode/jun/internal/terminal"
)

func TestAgentStarsOrderAndPruning(t *testing.T) {
	var stars agentStars
	l1, l2 := localStarKey(1), localStarKey(2)
	air1 := remoteStarKey(remote.Agent{Machine: "air", PaneID: "w1:p1"})
	air2 := remoteStarKey(remote.Agent{Machine: "air", PaneID: "w1:p2"})
	mini1 := remoteStarKey(remote.Agent{Machine: "mini", PaneID: "w1:p1"})
	gpu1 := remoteStarKey(remote.Agent{Machine: "gpu", PaneID: "w1:p1"})

	if !stars.toggle(l1, "") || !stars.toggle(air1, "term_a1") || !stars.toggle(l2, "") {
		t.Fatal("initial toggles did not return true")
	}
	// Unstar and re-star l1: moves to the end, no duplicates.
	if stars.toggle(l1, "") {
		t.Fatal("unstarring l1 returned true")
	}
	if !stars.toggle(l1, "") {
		t.Fatal("re-starring l1 returned false")
	}
	stars.toggle(air2, "term_a2")
	stars.toggle(mini1, "term_m1")
	stars.toggle(gpu1, "term_g1")

	gotKeys := func() []starKey {
		out := make([]starKey, len(stars.entries))
		for i, e := range stars.entries {
			out[i] = e.Key
		}
		return out
	}
	want := []starKey{air1, l2, l1, air2, mini1, gpu1}
	if got := gotKeys(); !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	// pruneLocalLive drops missing local terminals (closed or exited to bare shell), leaving surviving local and remote stars.
	stars.pruneLocalLive(map[terminal.ID]agentInfo{l1.Local: {Kind: agent.Claude, Status: agent.Idle}})
	if stars.has(l2) || !stars.has(l1) || !stars.has(air1) {
		t.Fatalf("after pruneLocalLive (l1 alive): %v", gotKeys())
	}
	stars.pruneLocalLive(map[terminal.ID]agentInfo{})
	if stars.has(l1) {
		t.Fatal("pruneLocalLive kept local star after agent exited to shell")
	}
	if !stars.has(air1) {
		t.Fatal("pruneLocalLive dropped a remote star")
	}

	// pruneRemote:
	// - air is connected: air1 has a new TerminalID (pruned), air2 vanished (pruned)
	// - mini is connected with 0 agents: mini1 pruned
	// - gpu is offline: gpu1 preserved
	// - connecting machine: preserved
	conn1 := remoteStarKey(remote.Agent{Machine: "box", PaneID: "w1:p1"})
	stars.toggle(conn1, "term_b1")
	airKeep := remoteStarKey(remote.Agent{Machine: "air", PaneID: "w1:p3"})
	stars.toggle(airKeep, "term_a3")

	stars.pruneRemote(remote.Snapshot{
		Machines: []remote.MachineSnapshot{
			{
				Config: settings.Remote{Name: "air"},
				State:  remote.StateConnected,
				Agents: []remote.Agent{
					{Machine: "air", PaneID: "w1:p1", TerminalID: "term_reused"},
					{Machine: "air", PaneID: "w1:p3", TerminalID: "term_a3", Name: "renamed", Status: agent.Working},
				},
			},
			{
				Config: settings.Remote{Name: "mini"},
				State:  remote.StateConnected,
				Agents: nil,
			},
			{
				Config: settings.Remote{Name: "gpu"},
				State:  remote.StateOffline,
			},
			{
				Config: settings.Remote{Name: "box"},
				State:  remote.StateConnecting,
			},
		},
	})
	wantAfter := []starKey{gpu1, conn1, airKeep}
	if got := gotKeys(); !slices.Equal(got, wantAfter) {
		t.Fatalf("after pruneRemote got %v, want %v", got, wantAfter)
	}
}

func TestAgentStarsClearVisiblePreservesOfflineAndResetsAllViews(t *testing.T) {
	a, _, sessions := agentsApp(t)
	airAg := remote.Agent{Machine: "air", PaneID: "w1:p1", TerminalID: "t1", Name: "agy-air", Kind: agent.Agy, Status: agent.Idle}
	gpuAg := remote.Agent{Machine: "gpu", PaneID: "w1:p1", TerminalID: "t2", Name: "agy-gpu", Kind: agent.Agy, Status: agent.Idle}

	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{
			{Config: settings.Remote{Name: "air"}, State: remote.StateConnected, Agents: []remote.Agent{airAg}},
			{Config: settings.Remote{Name: "gpu"}, State: remote.StateOffline},
		},
	})

	a.stars.toggle(localStarKey(sessions[0].ID), "")
	a.stars.toggle(remoteStarKey(airAg), airAg.TerminalID)
	a.stars.toggle(remoteStarKey(gpuAg), gpuAg.TerminalID)

	st1 := a.agentsState(layout.ViewID(101))
	st2 := a.agentsState(layout.ViewID(102))
	st1.starredOnly, st1.followed = true, sessions[0].ID
	st2.starredOnly, st2.followed = true, sessions[1].ID

	a.clearVisibleStars()

	if a.stars.has(localStarKey(sessions[0].ID)) || a.stars.has(remoteStarKey(airAg)) {
		t.Fatalf("clearVisibleStars left online stars: %+v", a.stars.entries)
	}
	if !a.stars.has(remoteStarKey(gpuAg)) {
		t.Fatal("clearVisibleStars dropped star on offline remote machine")
	}
	if st1.starredOnly || st2.starredOnly || st1.followed != 0 || st2.followed != 0 {
		t.Fatalf("clearVisibleStars did not reset all agent views: st1=%+v st2=%+v", st1, st2)
	}
}

func TestAgentStarsRightClickMenuAndRemote(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	// Add a cross-project agent (ProjectName != current project "Jun").
	other, err := a.terminals.Create("OtherProj", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a.agents[other.ID] = agentInfo{agent.Claude, agent.Idle}

	remoteAg := remote.Agent{
		Machine: "air", PaneID: "w1:p1", TerminalID: "t1",
		Name: "agy-web", Title: "web", CWD: "/work/web",
		Kind: agent.Agy, Status: agent.Working,
	}
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  remote.StateConnected,
			Agents: []remote.Agent{remoteAg},
		}},
	})
	resize(tt, 1440, 900)

	// No star filter chip before any agent is starred.
	if _, ok := tt.Find("Starred, 1"); ok {
		t.Fatal("star filter chip shown when nothing is starred")
	}

	// Focus sessions[0]'s terminal so it becomes "current", then star via context menu.
	click(t, tt, fmt.Sprintf("Terminal content %d", sessions[0].ID))
	tt.Frame()
	if err := tt.RightClick(a.agentLabel(sessions[0])); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Star", "-", "Review Changes"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("current-project menu = %q, want %q", tt.Menu(), want)
	}
	if err := tt.ChooseMenuItem("Star"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// agentLabel includes ", starred" while keeping ", current" as final suffix.
	lbl := a.agentLabel(sessions[0])
	if !strings.Contains(lbl, ", starred") || !strings.HasSuffix(lbl, ", current") {
		t.Fatalf("unexpected starred current label: %q", lbl)
	}
	if !tt.HasText("★") {
		t.Fatal("missing ★ indicator on starred row")
	}
	if _, ok := tt.Find("Starred, 1"); !ok {
		t.Fatal("missing Starred, 1 toggle chip after starring")
	}
	// Top bar keeps full-list counts unchanged.
	for _, count := range []string{"All 5", "Waiting 1", "Working 2", "Idle 2"} {
		if !tt.HasText(count) {
			t.Fatalf("missing full-list count %q in %v", count, tt.Texts())
		}
	}

	// Cross-project agent menu has no dangling separator and no Review Changes.
	if err := tt.RightClick(a.agentLabel(other)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Star", "Clear Stars"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("cross-project menu = %q, want %q", tt.Menu(), want)
	}
	// Close menu by opening remote agent menu instead.
	remoteLbl := a.remoteAgentLabel(remoteAg, remoteDetail(remoteAg), false)
	if err := tt.RightClick(remoteLbl); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Star", "Clear Stars"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("remote agent menu = %q, want %q", tt.Menu(), want)
	}
	if err := tt.ChooseMenuItem("Star"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Starred, 2"); !ok {
		t.Fatal("missing Starred, 2 chip after starring remote agent")
	}
	remoteStarredLbl := a.remoteAgentLabel(remoteAg, remoteDetail(remoteAg), true)
	if _, ok := tt.Find(remoteStarredLbl); !ok {
		t.Fatalf("remote row label did not update to %q", remoteStarredLbl)
	}

	// Right-clicking starred local agent offers Unstar and Clear Stars before Review Changes.
	if err := tt.RightClick(a.agentLabel(sessions[0])); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Unstar", "Clear Stars", "-", "Review Changes"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("starred current-project menu = %q, want %q", tt.Menu(), want)
	}
	if err := tt.ChooseMenuItem("Unstar"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Starred, 1"); !ok {
		t.Fatal("chip did not drop to Starred, 1 after unstarring")
	}
}

func TestAgentStarsFilterStableOrderAndLeadMarker(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	idle, lead, waiting := sessions[0], sessions[1], sessions[2]
	a.names[lead.ID] = "达芬奇"
	a.names[waiting.ID] = "普朗克"
	a.leads[waiting.ID] = lead.ID

	remoteAg := remote.Agent{
		Machine: "air", PaneID: "w1:p1", TerminalID: "t1",
		Name: "agy-air", Title: "web", CWD: "/work/web",
		Kind: agent.Agy, Status: agent.Working,
	}
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  remote.StateConnected,
			Agents: []remote.Agent{remoteAg},
		}},
	})
	resize(tt, 1440, 900)

	// Star in explicit order: idle (1st), remote (2nd), waiting/member (3rd).
	a.stars.toggle(localStarKey(idle.ID), "")
	a.stars.toggle(remoteStarKey(remoteAg), remoteAg.TerminalID)
	a.stars.toggle(localStarKey(waiting.ID), "")
	tt.Frame()

	// Toggle starred-only filter on.
	click(t, tt, "Starred, 3")
	tt.Frame()

	// Unstarred lead is hidden; starred member shows its lead marker "↳ 达芬奇".
	if _, ok := tt.Find(a.agentLabel(lead)); ok {
		t.Fatal("unstarred lead still shown in starred-only mode")
	}
	if !tt.HasText("↳ 达芬奇") {
		t.Fatalf("starred member missing lead marker in %v", tt.Texts())
	}
	if _, ok := tt.Find("Clear Stars"); !ok {
		t.Fatal("Clear Stars button missing in starred-only mode")
	}

	remoteRowRect := func(ag remote.Agent) float32 {
		r, ok := tt.Find(a.remoteAgentLabel(ag, remoteDetail(ag), true))
		if !ok {
			t.Fatalf("remote starred row not found")
		}
		return r.Y
	}
	y1, y2, y3 := row(t, tt, a, idle).Y, remoteRowRect(remoteAg), row(t, tt, a, waiting).Y
	if !(y1 < y2 && y2 < y3) {
		t.Fatalf("initial starred Y order = (%v, %v, %v), want strictly increasing", y1, y2, y3)
	}

	// Flip statuses wildly (Working ↔ Idle ↔ Waiting): starred order must NOT move.
	a.agents[idle.ID] = agentInfo{agent.Claude, agent.Working}
	a.agents[waiting.ID] = agentInfo{agent.Pi, agent.Idle}
	remoteAg.Status = agent.Waiting
	a.applyRemoteSnapshot(remote.Snapshot{
		Machines: []remote.MachineSnapshot{{
			Config: settings.Remote{Name: "air", SSH: "newmac"},
			State:  remote.StateConnected,
			Agents: []remote.Agent{remoteAg},
		}},
	})
	tt.Frame()

	y1, y2, y3 = row(t, tt, a, idle).Y, remoteRowRect(remoteAg), row(t, tt, a, waiting).Y
	if !(y1 < y2 && y2 < y3) {
		t.Fatalf("starred Y order changed after status flip: (%v, %v, %v)", y1, y2, y3)
	}

	// Clicking Clear Stars exits starred-only mode and restores the full list.
	click(t, tt, "Clear Stars")
	tt.Frame()
	if _, ok := tt.Find(a.agentLabel(lead)); !ok {
		t.Fatal("full list not restored after Clear Stars")
	}
	if _, ok := tt.Find("Starred, 3"); ok {
		t.Fatal("Starred chip remained after Clear Stars")
	}

	// Unstarring the last starred agent while in starred-only mode auto-exits to full list.
	a.stars.toggle(localStarKey(idle.ID), "")
	tt.Frame()
	click(t, tt, "Starred, 1")
	tt.Frame()
	if _, ok := tt.Find(a.agentLabel(lead)); ok {
		t.Fatal("did not enter starred-only mode")
	}
	if err := tt.RightClick(a.agentLabel(idle)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Unstar"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find(a.agentLabel(lead)); !ok {
		t.Fatal("did not auto-exit starred-only mode after unstarring last agent")
	}
}

func TestAgentStarsShortWindowDoesNotFold(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.CenterPercent = 76
	for _, k := range []layout.ViewKind{layout.ViewTasks, layout.ViewMessages} {
		a.toggleGlobalView(a.globalOf(k).ID)
	}
	addAgents(t, a, agent.Working, agent.Idle, agent.Idle)
	resize(tt, 1440, 330)

	// Confirm full mode folds idle agents at this height.
	if _, ok := tt.Find(a.agentLabel(sessions[0])); ok {
		t.Fatal("expected idle agent to be folded in full mode at height 330")
	}

	// Star the idle agent and switch to starred-only: it must render without folding.
	a.stars.toggle(localStarKey(sessions[0].ID), "")
	tt.Frame()
	click(t, tt, "Starred, 1")
	tt.Frame()
	if _, ok := tt.Find(a.agentLabel(sessions[0])); !ok {
		t.Fatal("starred idle agent was folded in starred-only mode")
	}
}

func TestAgentStarsPreservesScrollOnToggle(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.CenterPercent = 76
	for _, k := range []layout.ViewKind{layout.ViewTasks, layout.ViewMessages} {
		a.toggleGlobalView(a.globalOf(k).ID)
	}
	// Make enough Working agents so the list overflows and is scrollable.
	addAgents(t, a,
		agent.Working, agent.Working, agent.Working, agent.Working,
		agent.Working, agent.Working, agent.Working, agent.Working,
		agent.Working, agent.Working, agent.Working, agent.Working,
	)
	resize(tt, 1440, 420)

	// Focus the top Waiting agent as the current terminal so we verify returning
	// from starred-only keeps the scroll offset instead of jumping back to it.
	a.lastTerminal = sessions[2].ID
	tt.Frame()

	st := a.agentsState(a.globalOf(layout.ViewAgents).ID)
	a.stars.toggle(localStarKey(sessions[1].ID), "")
	tt.Frame()

	first := row(t, tt, a, sessions[2])
	tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 0, 200)
	tt.Frame()
	if st.allScroll.Y <= 0 {
		t.Fatalf("expected full list to scroll down, got Y=%v", st.allScroll.Y)
	}
	wantY := st.allScroll.Y
	lastSession := a.terminals.All()[len(a.terminals.All())-1]
	wantRowY := row(t, tt, a, lastSession).Y

	// Toggle starred-only on, then off: full list must stay at wantY.
	click(t, tt, "Starred, 1")
	tt.Frame()
	if !st.starredOnly {
		t.Fatal("expected starredOnly to be active")
	}
	click(t, tt, "Starred, 1")
	tt.Frame()
	if st.starredOnly {
		t.Fatal("expected starredOnly to be inactive")
	}
	if st.allScroll.Y != wantY {
		t.Fatalf("full list scroll changed after toggle: got %v, want %v", st.allScroll.Y, wantY)
	}
	if gotRowY := row(t, tt, a, lastSession).Y; gotRowY != wantRowY {
		t.Fatalf("bottom row Y moved after toggle: got %v, want %v", gotRowY, wantRowY)
	}
}
