package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

func TestAReplyBringsItsMessageUp(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	asked := say(t, a, sessions[0], "Oldest").Created
	say(t, a, sessions[0], "Middle")
	say(t, a, sessions[0], "Newest")
	tt.Frame()
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.Key3), ui.Key3)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	for range 3 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if *a.messagesList.Selected != 2 {
		t.Fatalf("row %d", *a.messagesList.Selected)
	}
	reply(t, a, sessions[1], asked, "You answered")
	tt.Frame()
	if got := messageTexts(a); !slices.Equal(got, []string{"Oldest", "Newest", "Middle"}) {
		t.Fatalf("rows %v", got)
	}
	if !tt.HasText("You answered") {
		t.Fatalf("no reply in %v", tt.Texts())
	}
	if *a.messagesList.Selected != 0 {
		t.Fatalf("the choice left its message: row %d", *a.messagesList.Selected)
	}
}

func TestANewKindLeavesAMessageInPlace(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	asked := post(t, a, sessions[0], tool.Request{Text: "Oldest", Kind: tool.MessageAsk}).Created
	say(t, a, sessions[0], "Newest")
	if resp := update(t, a, sessions[0], tool.Request{Message: asked, Kind: tool.MessageDone}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	list := a.toolMessages()
	if !slices.Equal(messageTexts(a), []string{"Newest", "Oldest"}) || list[1].Kind != tool.MessageDone || len(list[1].Replies) != 0 {
		t.Fatalf("messages %+v", list)
	}
}

func TestARefusedUpdateChangesNothing(t *testing.T) {
	a, _, sessions := agentsApp(t)
	asked := post(t, a, sessions[0], tool.Request{Text: "It asks", Kind: tool.MessageAsk}).Created
	say(t, a, sessions[0], "Newest")
	if resp := update(t, a, sessions[0], tool.Request{Message: asked + 10, Kind: tool.MessageDone, Text: "x"}); resp.Error != fmt.Sprintf("no message %d", asked+10) {
		t.Fatalf("no such message: %q", resp.Error)
	}
	if resp := update(t, a, sessions[0], tool.Request{Message: asked, Kind: "urgent", Text: "x"}); resp.Error == "" {
		t.Fatal("took an unknown kind")
	}
	if resp := update(t, a, sessions[0], tool.Request{Message: asked, Text: " "}); resp.Error == "" {
		t.Fatal("took a blank reply")
	}
	outside := tool.Request{Op: tool.OpUpdateMessage, Message: asked, Kind: tool.MessageDone}
	if resp := a.uiAnswers(outside, nil)[tool.OpUpdateMessage](); !strings.HasPrefix(resp.Error, "caller is not a terminal of this Jun") {
		t.Fatalf("from outside Jun: %q", resp.Error)
	}
	list := a.toolMessages()
	if !slices.Equal(messageTexts(a), []string{"Newest", "It asks"}) || list[1].Kind != tool.MessageAsk || len(list[1].Replies) != 0 {
		t.Fatalf("messages %+v", list)
	}
}

func TestAMessageSentByMistakeGoes(t *testing.T) {
	a, _, sessions := agentsApp(t)
	shell := shellOf(t, sessions[0])
	say(t, a, sessions[0], "Oldest")
	mistake := say(t, a, sessions[0], "By mistake").Created
	say(t, a, sessions[0], "Newest")
	if resp := deleteMessage(a, nil, mistake); !strings.HasPrefix(resp.Error, "caller is not a terminal of this Jun") {
		t.Fatalf("from outside Jun: %q", resp.Error)
	}
	if resp := deleteMessage(a, shell, mistake); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	if got := messageTexts(a); !slices.Equal(got, []string{"Newest", "Oldest"}) {
		t.Fatalf("rows %v", got)
	}
	gone := fmt.Sprintf("no message %d", mistake)
	if resp := deleteMessage(a, shell, mistake); resp.Error != gone {
		t.Fatalf("deleted twice: %q", resp.Error)
	}
	if resp := update(t, a, sessions[0], tool.Request{Message: mistake, Text: "x"}); resp.Error != gone {
		t.Fatalf("updated once gone: %q", resp.Error)
	}
	if id := say(t, a, sessions[0], "Next").Created; id != mistake+2 {
		t.Fatalf("the next message is M%d", id)
	}
}

// The user only reads messages: no menu or key takes one out. An agent
// deleting the one chosen moves the choice to the next older row, or the
// newer one past the last.
func TestOnlyAgentsDeleteMessages(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	for _, text := range []string{"Oldest", "Middle", "Newest"} {
		say(t, a, sessions[0], text)
	}
	tt.Frame()
	if err := tt.RightClick("Middle"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Delete"); err == nil {
		t.Fatal("the user deleted a message from its menu")
	}
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.Key3), ui.Key3)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	for range 2 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	for _, key := range []ui.Key{ui.KeyBackspace, ui.KeyDelete} {
		tt.Key(0, key)
		tt.Frame()
	}
	if got := messageTexts(a); !slices.Equal(got, []string{"Newest", "Middle", "Oldest"}) || *a.messagesList.Selected != 1 {
		t.Fatalf("keys took a message out: rows %v, row %d chosen", got, *a.messagesList.Selected)
	}
	shell := shellOf(t, sessions[0])
	chosen := func() uint64 { return a.messageRows()[*a.messagesList.Selected].ID }
	if resp := deleteMessage(a, shell, chosen()); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	if got := messageTexts(a); !slices.Equal(got, []string{"Newest", "Oldest"}) || *a.messagesList.Selected != 1 {
		t.Fatalf("rows %v, row %d chosen", got, *a.messagesList.Selected)
	}
	if resp := deleteMessage(a, shell, chosen()); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	if got := messageTexts(a); !slices.Equal(got, []string{"Newest"}) || *a.messagesList.Selected != 0 {
		t.Fatalf("past the last: rows %v, row %d chosen", got, *a.messagesList.Selected)
	}
}

func TestDeletingAfterReorderingKeepsTheMessageSelection(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	session := sessions[0]
	warning := post(t, a, session, tool.Request{Text: "Warning", Kind: tool.MessageWarn}).Created
	older := say(t, a, session, "Older news").Created
	newer := say(t, a, session, "Newer news").Created
	ask := post(t, a, session, tool.Request{Text: "Ask", Kind: tool.MessageAsk}).Created
	tt.Frame()
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tt.Key(platformMods(ui.Super, ui.Key3), ui.Key3)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	for range 2 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	checkChoice := func(want uint64) {
		t.Helper()
		rows := a.messageRows()
		row := *a.messagesList.Selected
		if row < 0 || row >= len(rows) || rows[row].ID != want {
			t.Fatalf("row %d chosen, want M%d among %v", row, want, messageTexts(a))
		}
	}
	checkChoice(warning)
	if resp := update(t, a, session, tool.Request{Message: warning, Kind: tool.MessageDone}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	shell := shellOf(t, session)
	if resp := deleteMessage(a, shell, newer); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	tt.Frame()
	checkChoice(warning)

	// Delete the selected message after it moves to the top, then delete
	// its successor before the list has a chance to build again.
	if resp := update(t, a, session, tool.Request{Message: warning, Kind: tool.MessageAsk, Text: "Waiting again"}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	for _, id := range []uint64{warning, ask} {
		if resp := deleteMessage(a, shell, id); resp.Error != "" {
			t.Fatal(resp.Error)
		}
	}
	tt.Frame()
	checkChoice(older)
}

func TestAMessageKeepsItsLatestReplies(t *testing.T) {
	a, _, sessions := agentsApp(t)
	id := say(t, a, sessions[0], "Busy").Created
	for i := range tool.MaxReplies + 2 {
		reply(t, a, sessions[0], id, fmt.Sprintf("Reply %d", i))
	}
	replies := a.toolMessages()[0].Replies
	if len(replies) != tool.MaxReplies || replies[0].Text != "Reply 2" {
		t.Fatalf("%d replies from %q", len(replies), replies[0].Text)
	}
}

func TestMessagesListAsTheyShow(t *testing.T) {
	a, _, sessions := agentsApp(t)
	first := post(t, a, sessions[0], tool.Request{Title: "It asks", Kind: tool.MessageAsk, Target: target(tool.TargetTerminal, sessions[1].ID, "")}).Created
	say(t, a, sessions[0], "Plain news")
	reply(t, a, sessions[0], first, "You answered")
	resp := a.uiAnswers(tool.Request{Op: tool.OpMessages}, nil)[tool.OpMessages]()
	if len(resp.Messages) != 2 {
		t.Fatalf("messages %+v", resp.Messages)
	}
	top, news := resp.Messages[0], resp.Messages[1]
	if top.ID != first || top.Kind != tool.MessageAsk || top.Project != "Jun" || top.Replies[0].Text != "You answered" {
		t.Fatalf("top %+v", top)
	}
	if news.Link != "" || news.Project != "" {
		t.Fatalf("plain news %+v", news)
	}
	if want := fmt.Sprintf("terminal:%d", sessions[1].ID); top.Link != want {
		t.Fatalf("link %q, not %q", top.Link, want)
	}
}

// A task that ends settles the messages about it that wait on the user,
// once, and leaves the rest.
func TestATaskEndingSettlesItsAsks(t *testing.T) {
	a, _, sessions := agentsApp(t)
	from := shellOf(t, sessions[0])
	goal, err := a.toolAddGoal(tool.Request{Item: &tool.Item{Title: ptr("Ship"), Outcome: ptr("Shipped")}}, from)
	if err != nil {
		t.Fatal(err)
	}
	add := func(title string) int {
		id, err := a.toolAddTask(tool.Request{Item: &tool.Item{Goal: &goal, Title: ptr(title)}}, from)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	task, other := add("Merge"), add("Release")
	ask := post(t, a, sessions[0], tool.Request{Text: "Merge it?", Kind: tool.MessageAsk, Task: task}).Created
	warn := post(t, a, sessions[0], tool.Request{Text: "Tests flaky", Kind: tool.MessageWarn, Task: task}).Created
	info := post(t, a, sessions[0], tool.Request{Text: "Started", Task: task}).Created
	elsewhere := post(t, a, sessions[0], tool.Request{Text: "Release when?", Kind: tool.MessageAsk, Task: other}).Created
	kind := func(id uint64) tool.MessageKind {
		return a.messages[slices.IndexFunc(a.messages, func(m message) bool { return m.ID == id })].Kind
	}
	set := func(item tool.Item) {
		item.ID = task
		if err := a.toolUpdateTask(tool.Request{Item: &item}, from); err != nil {
			t.Fatal(err)
		}
	}
	set(tool.Item{State: ptr("doing")})
	if kind(ask) != tool.MessageAsk {
		t.Fatal("a task at work settled its ask")
	}
	set(tool.Item{State: ptr("done")})
	if kind(ask) != tool.MessageDone || kind(warn) != tool.MessageDone || kind(info) != tool.MessageInfo || kind(elsewhere) != tool.MessageAsk {
		t.Fatalf("kinds %s %s %s %s", kind(ask), kind(warn), kind(info), kind(elsewhere))
	}
	// Asked again about the ended task, the user is asked until it ends anew.
	again := post(t, a, sessions[0], tool.Request{Text: "Tag it?", Kind: tool.MessageAsk, Task: task}).Created
	set(tool.Item{Title: ptr("Merge the branch")})
	if kind(again) != tool.MessageAsk || a.openAsks(task) != 1 {
		t.Fatal("a task ended before settled a later ask")
	}
	// A task taken out settles its asks too: none waits on what is gone.
	if err := a.toolDeleteTask(tool.Request{Item: &tool.Item{ID: other}}, from); err != nil {
		t.Fatal(err)
	}
	if kind(elsewhere) != tool.MessageDone {
		t.Fatal("an ask outlived its task")
	}
}
