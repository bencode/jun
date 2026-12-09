package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

func TestKeysGoThroughMessages(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	hidden := sessions[slices.IndexFunc(sessions, func(s *terminal.Session) bool { return !a.terminalOnScreen(s.ID) })]
	link(t, a, sessions[0], "Older", target(tool.TargetTerminal, hidden.ID, ""))
	say(t, a, sessions[1], "Newer")
	tt.Frame()
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.Key3), ui.Key3)
	tt.Frame()
	if !tt.Focused("Messages") {
		t.Fatal("⌘3 did not reach Messages")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if *a.messagesList.Selected != 1 || a.peek.id != 0 {
		t.Fatalf("row %d, peek %d", *a.messagesList.Selected, a.peek.id)
	}
	say(t, a, sessions[2], "Newest")
	tt.Frame()
	if *a.messagesList.Selected != 2 {
		t.Fatalf("the choice left its message: row %d", *a.messagesList.Selected)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.peek.id != hidden.ID {
		t.Fatalf("peeking %d", a.peek.id)
	}
}

func TestALongMessageFolds(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	hidden := sessions[slices.IndexFunc(sessions, func(s *terminal.Session) bool { return !a.terminalOnScreen(s.ID) })]
	say(t, a, sessions[0], "Short")
	tt.Frame()
	tt.Frame()
	if tt.HasText("Show more") {
		t.Fatal("a short text folds")
	}
	link(t, a, sessions[0], strings.Repeat("A long report of what happened. ", 40), target(tool.TargetTerminal, hidden.ID, ""))
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Show more"); err != nil {
		t.Fatalf("%v in %v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("Show less") || a.peek.id != 0 {
		t.Fatalf("opening it peeked %d, or did not open: %v", a.peek.id, tt.Texts())
	}

	// The click left the keyboard on the list, with that row chosen.
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if !tt.HasText("Show more") {
		t.Fatal("← did not fold it")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.HasText("Show less") {
		t.Fatal("→ did not open it")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.peek.id != hidden.ID {
		t.Fatalf("↩ peeked %d", a.peek.id)
	}
}

func TestFoldingKeepsTheRowInView(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	say(t, a, sessions[0], strings.Repeat("A long report of what happened. ", 120))
	for i := range 40 {
		say(t, a, sessions[0], fmt.Sprintf("Message %d", i))
	}
	tt.Frame()
	tt.Frame()
	long := len(a.messages) - 1 // the row of the oldest
	a.setMessageWhole(a.messages[0].ID, true)
	a.messagesList.ScrollIntoView(long)
	tt.Frame()
	tt.Frame()
	a.setMessageWhole(a.messages[0].ID, false)
	tt.Frame()
	tt.Frame()
	if first, last := a.messagesList.Visible(); long < first || long > last {
		t.Fatalf("row %d is out of %d to %d", long, first, last)
	}
}

func TestRowsStayWhileScrolledAway(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	for i := range 60 {
		say(t, a, sessions[0], fmt.Sprintf("Message %d", i))
	}
	tt.Frame()
	tt.Frame()
	a.messagesList.ScrollIntoView(45)
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find("Message 20")
	if !ok {
		t.Fatalf("not in %v", tt.Texts())
	}
	say(t, a, sessions[0], "One more")
	tt.Frame()
	tt.Frame()
	if after, ok := tt.Find("Message 20"); !ok || after.Y != before.Y {
		t.Fatalf("it moved from %v to %v", before, after)
	}
}

func TestMessageAge(t *testing.T) {
	a := testNewApp(t)
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.Local)
	for age, want := range map[time.Duration]string{
		59 * time.Second: "just now",
		5 * time.Minute:  "5 min ago",
		3 * time.Hour:    "3 h ago",
		48 * time.Hour:   "11-03 12:00",
	} {
		if got := a.messageAge(now, now.Add(-age)); got != want {
			t.Errorf("%v ago: %q", age, got)
		}
	}
}

func TestRepliesFold(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	id := say(t, a, sessions[0], "Short").Created
	for i := range repliesShown {
		reply(t, a, sessions[0], id, fmt.Sprintf("Reply %d", i))
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("Show more") || !tt.HasText("Reply 0") {
		t.Fatalf("replies that fit: %v", tt.Texts())
	}
	reply(t, a, sessions[0], id, "Reply 3")
	tt.Frame()
	tt.Frame()
	if tt.HasText("Reply 0") || !tt.HasText("Reply 3") || !tt.HasText("1 earlier") {
		t.Fatalf("folded: %v", tt.Texts())
	}
	if err := tt.Click("Show more"); err != nil {
		t.Fatalf("%v in %v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("Reply 0") || tt.HasText("1 earlier") {
		t.Fatalf("opened: %v", tt.Texts())
	}
}

// Messages lists what waits on the user first, a question before a
// warning, then the latest active; the tool lists them by time alone.
func TestMessagesForTheUserComeFirst(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	kinds := []struct {
		text string
		kind tool.MessageKind
	}{{"Old ask", tool.MessageAsk}, {"Warning", tool.MessageWarn}, {"News", tool.MessageInfo}, {"New ask", tool.MessageAsk}, {"Done", tool.MessageDone}}
	ids := map[string]uint64{}
	for _, k := range kinds {
		ids[k.text] = post(t, a, sessions[0], tool.Request{Text: k.text, Kind: k.kind}).Created
	}
	rows := func() []string {
		var texts []string
		for _, m := range a.messageRows() {
			texts = append(texts, m.Text)
		}
		return texts
	}
	if got := rows(); !slices.Equal(got, []string{"New ask", "Old ask", "Warning", "Done", "News"}) {
		t.Fatalf("rows %v", got)
	}
	reply(t, a, sessions[1], ids["Old ask"], "Still waiting")
	reply(t, a, sessions[1], ids["News"], "More news")
	if got := rows(); !slices.Equal(got, []string{"Old ask", "New ask", "Warning", "News", "Done"}) {
		t.Fatalf("after replies, rows %v", got)
	}
	if got := messageTexts(a); !slices.Equal(got, []string{"News", "Old ask", "Done", "New ask", "Warning"}) {
		t.Fatalf("the tool lists %v", got)
	}
	// Deleting the row chosen chooses the row below it as Messages lists them.
	tt.Frame()
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.Key3), ui.Key3)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if resp := deleteMessage(a, shellOf(t, sessions[0]), ids["New ask"]); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	if got := rows(); !slices.Equal(got, []string{"Old ask", "Warning", "News", "Done"}) || *a.messagesList.Selected != 1 {
		t.Fatalf("rows %v, row %d chosen", got, *a.messagesList.Selected)
	}
}

// The title of Messages counts what waits on the user, while anything
// does.
func TestTheTitleOfMessagesCountsWhatWaits(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	say(t, a, sessions[0], "News")
	tt.Frame()
	if !tt.HasText("Messages") || tt.HasText("Messages, 1 for you") {
		t.Fatalf("a count with nothing waiting: %v", tt.Texts())
	}
	asked := post(t, a, sessions[0], tool.Request{Text: "Merge it?", Kind: tool.MessageAsk}).Created
	post(t, a, sessions[0], tool.Request{Text: "The build broke", Kind: tool.MessageWarn})
	tt.Frame()
	if !tt.HasText("Messages, 2 for you") || !tt.HasText("2") {
		t.Fatalf("no count of 2 in %v", tt.Texts())
	}
	if resp := update(t, a, sessions[0], tool.Request{Message: asked, Kind: tool.MessageDone}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	if !tt.HasText("Messages, 1 for you") || tt.HasText("Messages, 2 for you") {
		t.Fatalf("the count did not follow: %v", tt.Texts())
	}
}
