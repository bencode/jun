package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

// Messages last across runs, numbered on: a link to a terminal whose name
// is a role is kept as the role, with the sender's role; a link to another
// terminal ends with the run. A role in a terminal peeks it; one in none
// offers to resume it.
func TestMessagesLastAcrossRuns(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	run := func() (*app, *ui.Tester, []*terminal.Session) {
		a, tt, sessions := agentsApp(t)
		a.restoreRoles(config)
		a.restoreGoals(config)
		a.restoreMessages(config)
		return a, tt, sessions
	}
	a, _, sessions := run()
	// The member's terminal is in no tab on screen, for a click to peek it.
	i := slices.IndexFunc(sessions, func(s *terminal.Session) bool { return !a.terminalOnScreen(s.ID) })
	if i < 0 {
		t.Fatal("every agent's terminal shows")
	}
	member, rest := sessions[i], slices.Delete(slices.Clone(sessions), i, i+1)
	lead, other := rest[0], rest[1]
	name := func(s *terminal.Session, role string) {
		t.Helper()
		own := tool.AgentSession{ID: fmt.Sprintf("s%d", s.ID), Path: fmt.Sprintf("/sessions/s%d.jsonl", s.ID)}
		if err := a.toolUpdateTerminal(tool.Request{Op: tool.OpUpdateTerminal, Terminal: uint64(s.ID), Name: &role,
			Sessions: tool.Sessions{Claude: own, Codex: own, Pi: own}}, shellOf(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	name(lead, "达芬奇")
	name(member, "费曼")
	ask := post(t, a, lead, tool.Request{Title: "费曼 asks to open a PR", Kind: tool.MessageAsk, Target: target(tool.TargetTerminal, member.ID, "")}).Created
	news := post(t, a, other, tool.Request{Text: "Tests pass", Target: target(tool.TargetTerminal, other.ID, "")}).Created
	own := post(t, a, member, tool.Request{Text: "Started", Target: target(tool.TargetRole, 0, "FEIMAN")})
	if own.Error != "no role FEIMAN" {
		t.Fatalf("a role that is not there: %q", own.Error)
	}
	listed := a.toolMessages()
	if listed[0].ID != news || listed[0].Link != fmt.Sprintf("terminal:%d", other.ID) || listed[0].From != "" ||
		listed[1].ID != ask || listed[1].Link != "role:费曼" || listed[1].From != "达芬奇" {
		t.Fatalf("messages %+v", listed)
	}
	m := a.messages[slices.IndexFunc(a.messages, func(m message) bool { return m.ID == ask })]
	if label := messageLinks[m.Link.Kind].label(a, m); label != fmt.Sprintf("费曼 #%d · Jun", member.ID) {
		t.Fatalf("label %q", label)
	}
	a.openMessage(m, false)
	if a.peek.id != member.ID {
		t.Fatalf("peeks %d, not the role's terminal %d", a.peek.id, member.ID)
	}

	next, tt, nextSessions := run()
	listed = next.toolMessages()
	if len(listed) != 2 || listed[0].Link != "" || listed[0].Text != "Tests pass" ||
		listed[1].Link != "role:费曼" || listed[1].From != "达芬奇" || listed[1].Project != "Jun" {
		t.Fatalf("next run's messages %+v", listed)
	}
	if id := say(t, next, nextSessions[0], "Next").Created; id != news+1 {
		t.Fatalf("the next message is M%d", id)
	}
	m = next.messages[slices.IndexFunc(next.messages, func(m message) bool { return m.ID == ask })]
	if !next.messageLive(m) || messageLinks[m.Link.Kind].label(next, m) != "费曼 · Jun" {
		t.Fatalf("the role's link: live %v, %q", next.messageLive(m), messageLinks[m.Link.Kind].label(next, m))
	}
	next.openMessage(m, false)
	if f := next.confirmation; !f.open || !f.safe || f.title != "Resume 费曼?" || !strings.Contains(f.detail, "费曼") {
		t.Fatalf("no offer to resume: %+v", f)
	}
	// The offer is safe: Enter takes it, Esc goes.
	resumed := false
	next.confirmSafe("Resume 费曼?", "", "Resume", func() { resumed = true })
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if !resumed || next.confirmation.open {
		t.Fatalf("Enter resumed %v, dialog open %v", resumed, next.confirmation.open)
	}
	resumed = false
	next.confirmSafe("Resume 费曼?", "", "Resume", func() { resumed = true })
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if resumed || next.confirmation.open {
		t.Fatalf("Esc resumed %v, dialog open %v", resumed, next.confirmation.open)
	}
}
