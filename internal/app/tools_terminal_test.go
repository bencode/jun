package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

func TestTerminalNamesAreUniqueWhileTheTerminalRuns(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	first, second := sessions[0], sessions[1]
	name := func(s *terminal.Session, name string) error {
		return a.toolUpdateTerminal(tool.Request{Op: tool.OpUpdateTerminal, Terminal: uint64(s.ID), Name: &name}, nil)
	}
	listed := func(id terminal.ID) string {
		t.Helper()
		for _, terminal := range a.toolTerminals(nil, 0) {
			if terminal.ID == uint64(id) {
				return terminal.Name
			}
		}
		t.Fatalf("terminal %d not listed", id)
		return ""
	}

	// Named, it is listed, told to watchers and shown in Agents.
	if err := name(first, "达芬奇"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if listed(first.ID) != "达芬奇" || a.agentEvents()[first.ID].Name != "达芬奇" || !tt.HasText("达芬奇") {
		t.Fatalf("named: listed %q, told %q, shown %v", listed(first.ID), a.agentEvents()[first.ID].Name, tt.HasText("达芬奇"))
	}
	if listed(second.ID) != "" {
		t.Fatalf("an unnamed terminal listed as %q", listed(second.ID))
	}

	// Another running terminal's name is refused; its own again is not.
	if err := name(second, "达芬奇"); err == nil || err.Error() != fmt.Sprintf(`name "达芬奇" is terminal %d's`, first.ID) {
		t.Fatalf("a name taken: %v", err)
	}
	if err := name(first, "达芬奇"); err != nil {
		t.Fatalf("its own name again: %v", err)
	}
	// Taken in another case, it is taken.
	if err := name(first, "Leonardo"); err != nil {
		t.Fatal(err)
	}
	if err := name(second, "leonardo"); err == nil {
		t.Fatal("a name taken in another case is not refused")
	}
	// Jun checks a name as the command does, for a request from elsewhere.
	for _, bad := range []string{"42", "a\nb", " a", strings.Repeat("x", tool.MaxName+1)} {
		if err := name(second, bad); err == nil {
			t.Errorf("name %q taken", bad)
		}
	}
	// A new name replaces it, and frees the old; none drops it.
	if err := name(first, "欧拉"); err != nil || listed(first.ID) != "欧拉" {
		t.Fatalf("renamed: %v, %q", err, listed(first.ID))
	}
	if err := name(second, "达芬奇"); err != nil {
		t.Fatalf("the old name, freed: %v", err)
	}
	if err := name(first, ""); err != nil || listed(first.ID) != "" {
		t.Fatalf("dropped: %v, %q", err, listed(first.ID))
	}
	if err := name(&terminal.Session{ID: 999}, "高斯"); err == nil || err.Error() != "no terminal 999" {
		t.Fatalf("no such terminal: %v", err)
	}

	// A terminal that ended gives its name up.
	second.Terminal.Send([]byte("exit\n"))
	eventually(t, "the shell to exit", second.Exited)
	if err := name(first, "达芬奇"); err != nil {
		t.Fatalf("the name of a terminal that ended: %v", err)
	}
	a.reapExitedTerminals(0)
	if _, ok := a.names[second.ID]; ok {
		t.Fatal("the name of a closed terminal is kept")
	}
}

func TestTerminalTimersAreSetOnAgentsOnly(t *testing.T) {
	a, _, sessions := agentsApp(t)
	lead, shell := sessions[0], sessions[1]
	delete(a.agents, shell.ID)
	update := func(req tool.Request) error {
		req.Op = tool.OpUpdateTerminal
		return a.toolUpdateTerminal(req, nil)
	}
	listed := func(id terminal.ID) *tool.Timer {
		t.Helper()
		for _, terminal := range a.toolTerminals(nil, 0) {
			if terminal.ID == uint64(id) {
				return terminal.Timer
			}
		}
		t.Fatalf("terminal %d not listed", id)
		return nil
	}

	before := time.Now()
	if err := update(tool.Request{Terminal: uint64(lead.ID), Every: 30 * time.Minute, Text: "看看新工单"}); err != nil {
		t.Fatal(err)
	}
	if got := listed(lead.ID); got == nil || got.Every != "30m" || got.Text != "看看新工单" || got.Next.Before(before.Add(30*time.Minute)) {
		t.Fatalf("periodic: %+v", got)
	}
	// A new timer replaces it; --no-timer drops it, the name kept.
	at := time.Now().Add(time.Hour)
	name := "达芬奇"
	if err := update(tool.Request{Terminal: uint64(lead.ID), At: at, Name: &name}); err != nil {
		t.Fatal(err)
	}
	if got := listed(lead.ID); got == nil || got.Every != "" || got.Text != "" || !got.Next.Equal(at) {
		t.Fatalf("once: %+v", got)
	}
	if err := update(tool.Request{Terminal: uint64(lead.ID), NoTimer: true}); err != nil || listed(lead.ID) != nil || a.names[lead.ID] != name {
		t.Fatalf("dropped: %v, %+v, %q", err, listed(lead.ID), a.names[lead.ID])
	}

	// Refused, nothing changes: not even the name that goes with it.
	other := "欧拉"
	for req, want := range map[tool.Request]string{
		{Terminal: uint64(shell.ID), Every: time.Minute, Name: &other}:     fmt.Sprintf("terminal %d runs no agent", shell.ID),
		{Terminal: uint64(lead.ID), Every: 30 * time.Second, Name: &other}: "interval must be whole seconds, at least 1m0s",
		{Terminal: uint64(lead.ID), Every: time.Minute, Text: "a\nb"}:      fmt.Sprintf("timer text must be one line of at most %d bytes", tool.MaxTimerText),
		{Terminal: uint64(lead.ID), Text: "ping"}:                          "a timer's text goes with an interval or a time",
		{Terminal: uint64(lead.ID), Every: time.Minute, NoTimer: true}:     "a timer cannot be set and dropped at once",
	} {
		if err := update(req); err == nil || err.Error() != want {
			t.Errorf("%+v: %v, want %q", req, err, want)
		}
	}
	if a.names[shell.ID] != "" || a.names[lead.ID] != name || len(a.timers) != 0 {
		t.Fatalf("changed on refusal: %q, %q, %v", a.names[shell.ID], a.names[lead.ID], a.timers)
	}
}

func TestTimersSignalIdleAgentsOnce(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	_, target, _ := testTerminals(t, a)
	shellOf(t, target)
	shown := 0
	show := func(input string) { // what Claude Code shows: its input box, the user's draft in it or not
		t.Helper()
		shown++
		done := fmt.Sprintf("⏺ Done %d.", shown)
		target.Terminal.Feed([]byte("\x1b[2J\x1b[H" + done + "\r\n──────\r\n❯ " + input + "\r\n──────\r\n"))
		eventually(t, "the input box", func() bool { return strings.Contains(target.Terminal.Text(), done) })
	}
	status := func(s agent.Status, now time.Time) {
		a.agents[target.ID] = agentInfo{Kind: agent.Claude, Status: s}
		a.publishAgents(now)
	}
	t0 := time.Now()
	status(agent.Working, t0.Add(-time.Minute))
	a.timers[target.ID] = agentTimer{every: time.Minute, next: t0, text: "ping"}
	fired := func(now time.Time) bool {
		next := a.timers[target.ID].next
		a.fireTimers(now)
		return !a.timers[target.ID].next.Equal(next)
	}

	show("")
	if fired(t0.Add(-time.Second)) || fired(t0) {
		t.Fatal("fired before due, or while the agent works")
	}
	status(agent.Idle, t0) // idle for a moment, between steps
	if fired(t0) {
		t.Fatal("fired before idle settled")
	}
	status(agent.Idle, t0.Add(idleSettle))
	if !fired(t0.Add(idleSettle)) || !a.timers[target.ID].next.Equal(t0.Add(idleSettle+time.Minute)) || !a.timers[target.ID].lastFired.Equal(t0.Add(idleSettle)) {
		t.Fatalf("not fired once idle, or next %v, lastFired %v", a.timers[target.ID].next, a.timers[target.ID].lastFired)
	}
	eventually(t, "the signal", func() bool { return strings.Contains(target.Terminal.Text(), "[jun-timer 1m] ping") })

	// Due while the user types: it waits, held nowhere, for the input to empty.
	later := t0.Add(time.Hour)
	show("half a thought")
	if fired(later) || len(a.heldSends[target.ID]) != 0 {
		t.Fatalf("fired over a draft, or held %q", a.heldSends[target.ID])
	}
	show("")
	if !fired(later) {
		t.Fatal("not fired once the input emptied")
	}

	// One that fires once goes once it has.
	a.timers[target.ID] = agentTimer{next: later}
	a.fireTimers(later)
	if _, ok := a.timers[target.ID]; ok {
		t.Fatal("a timer that fires once is kept")
	}
	eventually(t, "the signal", func() bool { return strings.Contains(target.Terminal.Text(), "[jun-timer "+later.Format("15:04")+"]") })

	// A terminal that ended gives its timer up.
	a.timers[target.ID] = agentTimer{every: time.Minute, next: later}
	target.Terminal.Send([]byte("exit\n"))
	eventually(t, "the shell to exit", target.Exited)
	a.reapExitedTerminals(0)
	if _, ok := a.timers[target.ID]; ok {
		t.Fatal("the timer of a closed terminal is kept")
	}
}

func TestRoleTimersPersistRestoreAndClear(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	rolesFile := roles.Path(configPath)

	a, tt := testApp(t)
	tt.Frame()
	a.restoreRoles(configPath)
	first, second, _ := testTerminals(t, a)
	firstCallers := shellOf(t, first)
	secondCallers := shellOf(t, second)

	showEmptyInput := func(s *terminal.Session, tag string) {
		t.Helper()
		s.Terminal.Feed([]byte("\x1b[2J\x1b[H⏺ " + tag + "\r\n──────\r\n❯ \r\n──────\r\n"))
		eventually(t, "empty input "+tag, func() bool { return strings.Contains(s.Terminal.Text(), tag) })
	}
	setIdle := func(s *terminal.Session, now time.Time) {
		a.agents[s.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
		a.publishAgents(now.Add(-idleSettle))
		a.publishAgents(now)
	}
	update := func(req tool.Request, callers []int) error {
		req.Op = tool.OpUpdateTerminal
		return a.toolUpdateTerminal(req, callers)
	}

	// 1. Periodic timer on a named role: firing advances in memory without rewriting roles.json.
	name := "拉格朗日"
	a.agents[first.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	a.agents[second.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	from := time.Now().Truncate(time.Second).Add(-2 * time.Hour)
	if err := update(tool.Request{
		Terminal: uint64(first.ID),
		Name:     &name,
		Every:    30 * time.Minute,
		At:       from,
		Text:     "拉取日报",
		Sessions: tool.Sessions{Claude: tool.AgentSession{ID: "sess-1"}},
	}, firstCallers); err != nil {
		t.Fatal(err)
	}
	beforeBytes, err := os.ReadFile(rolesFile)
	if err != nil {
		t.Fatal(err)
	}
	showEmptyInput(first, "ready-1")
	fire1 := from.Add(5 * time.Minute)
	setIdle(first, fire1)
	a.fireTimers(fire1)
	if got := a.timers[first.ID].next; !got.Equal(from.Add(30 * time.Minute)) {
		t.Fatalf("after fire 1 next = %v, want %v", got, from.Add(30*time.Minute))
	}
	fire2 := from.Add(35 * time.Minute)
	a.fireTimers(fire2)
	if got := a.timers[first.ID].next; !got.Equal(from.Add(60 * time.Minute)) {
		t.Fatalf("after fire 2 next = %v, want %v", got, from.Add(60*time.Minute))
	}
	afterBytes, err := os.ReadFile(rolesFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("periodic fire rewrote roles.json:\nbefore:\n%s\nafter:\n%s", beforeBytes, afterBytes)
	}
	r, ok := a.roles.Named(name)
	if !ok || r.Timer == nil || r.Timer.Every != "30m" || !r.Timer.From.Equal(from) || r.Timer.Text != "拉取日报" {
		t.Fatalf("role timer changed after fires: %+v", r.Timer)
	}
	// toolRoles reports the saved timer definition.
	listed, err := a.toolRoles(tool.Request{Op: tool.OpRoles, Name: &name})
	if err != nil || len(listed) != 1 || listed[0].Timer == nil || listed[0].Timer.Every != "30m" || !listed[0].Timer.From.Equal(from) || listed[0].Timer.Text != "拉取日报" {
		t.Fatalf("toolRoles timer = %+v, err = %v", listed, err)
	}

	// 2. First terminal ends; another terminal takes the role and restores onto from + k*every.
	first.Terminal.Send([]byte("exit\n"))
	eventually(t, "first shell to exit", first.Exited)
	a.reapExitedTerminals(0)
	if _, ok := a.timers[first.ID]; ok {
		t.Fatal("ended terminal timer kept in memory")
	}
	if r, ok := a.roles.Named(name); !ok || r.Timer == nil {
		t.Fatalf("role timer dropped when terminal ended: %+v", r)
	}
	now := time.Now()
	if err := update(tool.Request{
		Terminal: uint64(second.ID),
		Name:     &name,
		Sessions: tool.Sessions{Claude: tool.AgentSession{ID: "sess-1"}},
	}, secondCallers); err != nil {
		t.Fatal(err)
	}
	restored, ok := a.timers[second.ID]
	if !ok || restored.every != 30*time.Minute || restored.text != "拉取日报" {
		t.Fatalf("restored periodic timer = %+v, ok=%v", restored, ok)
	}
	wantSlot := nextSlot(from, 30*time.Minute, now)
	if !restored.next.Equal(wantSlot) && !restored.next.Equal(wantSlot.Add(30*time.Minute)) {
		t.Fatalf("restored next = %v, want grid slot %v (from %v)", restored.next, wantSlot, from)
	}
	if restored.next.Sub(from)%(30*time.Minute) != 0 {
		t.Fatalf("restored next %v is not aligned to from %v + k*30m", restored.next, from)
	}

	// 4. --no-timer clears both in-memory timer and role.timer.
	if err := update(tool.Request{Terminal: uint64(second.ID), NoTimer: true}, secondCallers); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.timers[second.ID]; ok {
		t.Fatal("--no-timer left in-memory timer")
	}
	if r, _ := a.roles.Named(name); r.Timer != nil {
		t.Fatalf("--no-timer left role timer: %+v", r.Timer)
	}
	reloaded, err := roles.Load(rolesFile)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := reloaded.Named(name); r.Timer != nil {
		t.Fatalf("--no-timer left timer in roles.json: %+v", r.Timer)
	}

	// 3. One-shot timer whose at already passed: restores, fires once when idle, then clears from roles.json.
	pastAt := time.Now().Truncate(time.Second).Add(-10 * time.Minute)
	if err := update(tool.Request{Terminal: uint64(second.ID), At: pastAt, Text: "补发一次"}, secondCallers); err != nil {
		t.Fatal(err)
	}
	// Simulate restart: new app loads roles.json and adopts the role on a fresh terminal.
	a2, tt2 := testApp(t)
	tt2.Frame()
	a2.restoreRoles(configPath)
	fresh, _, _ := testTerminals(t, a2)
	shellOf(t, fresh)
	a2.agents[fresh.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	if err := a2.toolUpdateTerminal(tool.Request{Op: tool.OpUpdateTerminal, Terminal: uint64(fresh.ID), Name: &name}, nil); err != nil {
		t.Fatal(err)
	}
	if got, ok := a2.timers[fresh.ID]; !ok || got.every != 0 || !got.next.Equal(pastAt) || got.text != "补发一次" {
		t.Fatalf("restored one-shot timer = %+v, ok=%v", got, ok)
	}
	fresh.Terminal.Feed([]byte("\x1b[2J\x1b[H⏺ ready-2\r\n──────\r\n❯ \r\n──────\r\n"))
	eventually(t, "fresh empty input", func() bool { return strings.Contains(fresh.Terminal.Text(), "ready-2") })
	now2 := time.Now()
	a2.publishAgents(now2.Add(-idleSettle))
	a2.publishAgents(now2)
	a2.fireTimers(now2)
	if _, ok := a2.timers[fresh.ID]; ok {
		t.Fatal("one-shot timer stayed in memory after firing")
	}
	if r, _ := a2.roles.Named(name); r.Timer != nil {
		t.Fatalf("one-shot timer stayed in role after firing: %+v", r.Timer)
	}
	reloaded2, err := roles.Load(rolesFile)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := reloaded2.Named(name); r.Timer != nil {
		t.Fatalf("one-shot timer stayed in roles.json after firing: %+v", r.Timer)
	}
	eventually(t, "one-shot signal", func() bool {
		return strings.Contains(fresh.Terminal.Text(), "[jun-timer "+pastAt.Format("15:04")+"] 补发一次")
	})
}
