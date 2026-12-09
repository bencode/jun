package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/config"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

func post(t *testing.T, a *app, from *terminal.Session, req tool.Request) tool.Response {
	t.Helper()
	req.Op = tool.OpMessage
	return a.uiAnswers(req, shellOf(t, from))[tool.OpMessage]()
}

func update(t *testing.T, a *app, from *terminal.Session, req tool.Request) tool.Response {
	t.Helper()
	req.Op = tool.OpUpdateMessage
	return a.uiAnswers(req, shellOf(t, from))[tool.OpUpdateMessage]()
}

func reply(t *testing.T, a *app, from *terminal.Session, id uint64, text string) {
	t.Helper()
	if resp := update(t, a, from, tool.Request{Message: id, Text: text}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
}

// messageTexts are the messages' texts, the top row first.
func messageTexts(a *app) []string {
	list := a.toolMessages()
	texts := make([]string, len(list))
	for i, m := range list {
		texts[i] = m.Text
	}
	return texts
}

func say(t *testing.T, a *app, from *terminal.Session, text string) tool.Response {
	t.Helper()
	return post(t, a, from, tool.Request{Text: text})
}

func link(t *testing.T, a *app, from *terminal.Session, text string, to *tool.Target) {
	t.Helper()
	if resp := post(t, a, from, tool.Request{Text: text, Target: to}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
}

// brain adds a project with a terminal, beside testApp's.
func brain(t *testing.T, a *app) (string, *terminal.Session) {
	t.Helper()
	dir := t.TempDir()
	if err := a.state.AddProject("Brain", dir); err != nil {
		t.Fatal(err)
	}
	a.state.ActiveProject = "Jun"
	s, err := a.terminals.Create("Brain", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dir, s
}

func writeFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAnyTerminalTellsTheUser(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	req := tool.Request{Title: "It asks", Kind: tool.MessageAsk, Text: "Whether to open a PR"}
	if resp := post(t, a, sessions[0], req); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	if resp := post(t, a, sessions[0], tool.Request{Title: "Tests pass"}); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	if resp := say(t, a, sessions[0], " "); resp.Error == "" {
		t.Fatal("took a blank message")
	}
	outside := tool.Request{Op: tool.OpMessage, Text: "From outside"}
	if resp := a.uiAnswers(outside, nil)[tool.OpMessage](); !strings.HasPrefix(resp.Error, "caller is not a terminal of this Jun") {
		t.Fatalf("from outside Jun: %q", resp.Error)
	}
	tt.Frame()
	for _, text := range []string{"It asks", "Whether to open a PR", "Tests pass"} {
		if !tt.HasText(text) {
			t.Fatalf("no %q in %v", text, tt.Texts())
		}
	}
	if tt.HasText(fmt.Sprintf("#%d Jun", sessions[0].ID)) {
		t.Fatal("plain news has a tag")
	}

	// Plain news leads nowhere, by mouse or key.
	revealed := a.state.ActiveProject + fmt.Sprint(a.lastTerminal)
	if err := tt.Click("Whether to open a PR"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.peek.id != 0 || a.errorOpen || a.state.ActiveProject+fmt.Sprint(a.lastTerminal) != revealed {
		t.Fatalf("plain news went somewhere: peek %d, error %q", a.peek.id, a.errorMessage)
	}
}

// A loop in one project reports on all of them: what it links to tells the
// project, not where it runs.
func TestALinkTellsAMessagesProject(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	dir, other := brain(t, a)
	notes := writeFile(t, filepath.Join(dir, "notes.md"))
	outside := writeFile(t, filepath.Join(t.TempDir(), "elsewhere.md"))
	for _, c := range []struct {
		to      *tool.Target
		project string
		label   string
	}{
		{target(tool.TargetTerminal, other.ID, ""), "Brain", fmt.Sprintf("#%d Brain", other.ID)},
		{target(tool.TargetFile, 0, notes), "Brain", "Brain · notes.md"},
		{target(tool.TargetFile, 0, outside), "Jun", "Jun · elsewhere.md"},
		{target(tool.TargetProject, 0, "brain"), "Brain", "Brain"},
	} {
		link(t, a, sessions[0], "Report", c.to)
		m := a.messages[len(a.messages)-1]
		tt.Frame()
		if m.Project.Name != c.project || !tt.HasText(c.label) {
			t.Fatalf("%+v in %v", m, tt.Texts())
		}
	}
}

func TestAMessageFollowsItsProject(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	brain(t, a)
	link(t, a, sessions[0], "Go there", target(tool.TargetProject, 0, "Brain"))
	if err := a.state.RenameProject("Brain", "Mind"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Mind") {
		t.Fatalf("no new name in %v", tt.Texts())
	}
	if err := tt.Click("Go there"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.errorOpen || a.state.ActiveProject != "Mind" {
		t.Fatalf("in %s, error %q", a.state.ActiveProject, a.errorMessage)
	}
}

func TestTheLatestMessageShows(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	for i := range 60 {
		say(t, a, sessions[0], fmt.Sprintf("Message %d", i))
	}
	tt.Frame()
	tt.Frame()
	say(t, a, sessions[0], "The latest")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("The latest") {
		t.Fatal("the list moved away from the latest message")
	}
}

func TestALinkToNothingShowsNoMessage(t *testing.T) {
	a, _, sessions := agentsApp(t)
	for _, to := range []*tool.Target{
		target(tool.TargetTerminal, 999, ""), target(tool.TargetDiff, 999, ""), target(tool.TargetDiff, sessions[1].ID, ""),
		target(tool.TargetFile, 0, filepath.Join(t.TempDir(), "gone.md")), target(tool.TargetFile, 0, t.TempDir()),
		target(tool.TargetProject, 0, "Nothing"), target(tool.TargetPerspective, 0, "Work"),
	} {
		if resp := post(t, a, sessions[0], tool.Request{Text: "Report", Target: to}); resp.Error == "" {
			t.Errorf("took %+v", to)
		}
	}
	if len(a.messages) != 0 {
		t.Fatalf("kept %+v", a.messages)
	}
}

func TestAMessageTakesTheUserToItsTerminal(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	var s *terminal.Session
	for _, session := range sessions {
		if !a.terminalOnScreen(session.ID) {
			s = session
		}
	}
	if s == nil {
		t.Fatal("every agent's terminal shows")
	}
	link(t, a, sessions[0], "It waits", target(tool.TargetTerminal, s.ID, ""))
	a.messages = append(a.messages, message{ID: 99, Time: time.Now(), Text: "Of an ended terminal",
		Project: a.state.CurrentProject(), Link: target(tool.TargetTerminal, 999, "")})
	tt.Frame()
	if err := tt.Click("Of an ended terminal"); err != nil {
		t.Fatal(err)
	}
	if a.peek.id != 0 || a.errorOpen {
		t.Fatalf("an ended terminal's message: peek %d, error %q", a.peek.id, a.errorMessage)
	}
	if err := tt.Click("It waits"); err != nil {
		t.Fatal(err)
	}
	if a.peek.id != s.ID {
		t.Fatalf("peeking terminal %d", a.peek.id)
	}
	tt.Frame()
	if err := tt.Click("It waits"); err != nil { // a double click, which the row's button keeps from the list
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 {
		t.Fatalf("clicked again, it still peeks terminal %d", a.peek.id)
	}

	tt.Frame()
	if err := tt.ClickWith(clickMod, "It waits"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 || !a.terminalOnScreen(s.ID) {
		t.Fatalf("⌘-click: peek %d, on screen %v", a.peek.id, a.terminalOnScreen(s.ID))
	}

	// ⌘W closes no tab of the column from Global.
	a.focusRegion(a.state.Global.ID)
	tt.Frame()
	tabs := len(a.state.CurrentPerspective().Columns[0].Views)
	tt.Key(platformMods(ui.Super, ui.KeyW), ui.KeyW)
	tt.Frame()
	if len(a.state.CurrentPerspective().Columns[0].Views) != tabs {
		t.Fatal("⌘W closed a tab of the column")
	}

	delete(a.agents, s.ID)
	a.revealSession(sessions[0].ID)
	tt.Frame()
	if err := tt.Click("It waits"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.peek.id != 0 || !a.terminalOnScreen(s.ID) {
		t.Fatalf("a terminal running no agent: peek %d, on screen %v", a.peek.id, a.terminalOnScreen(s.ID))
	}
}

func fileTabs(a *app, path string) []*layout.View {
	var views []*layout.View
	for _, p := range a.state.Projects {
		for _, perspective := range p.Perspectives {
			for _, r := range perspective.Columns {
				for _, v := range r.Views {
					if v.File != nil && v.File.Path == filepath.Base(path) {
						views = append(views, v)
					}
				}
			}
		}
	}
	return views
}

func TestAMessageKeepsAResourceToOneTab(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	dir, _ := brain(t, a)
	notes := writeFile(t, filepath.Join(dir, "notes.md"))
	link(t, a, sessions[0], "The report", target(tool.TargetFile, 0, notes))
	tt.Frame()

	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if views := fileTabs(a, notes); a.state.ActiveProject != "Brain" || len(views) != 1 || views[0].ProjectName != "Brain" {
		t.Fatalf("in %s: %+v", a.state.ActiveProject, views)
	}

	a.selectProject("Jun")
	tt.Frame()
	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if views := fileTabs(a, notes); a.state.ActiveProject != "Brain" || len(views) != 1 {
		t.Fatalf("back in %s: %+v", a.state.ActiveProject, views)
	}

	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("The report"); err != nil {
		t.Fatal(err)
	}
	if !a.errorOpen {
		t.Fatal("a file gone since says nothing")
	}
}

func TestAMessageKeepsADiffToOneTab(t *testing.T) {
	a := testNewApp(t)
	if err := a.state.AddProject("Jun", gitRepo(t)); err != nil {
		t.Fatal(err)
	}
	a.state.GlobalVisible = true
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	project := a.state.CurrentProject()
	s, err := a.terminals.Create("Jun", project.CWD, nil)
	if err != nil {
		t.Fatal(err)
	}
	diff := target(tool.TargetDiff, s.ID, "")
	onUI := func(fn func()) bool { fn(); return true }
	a.awaitRepo(nil, onUI, diff, func() bool { return false })
	link(t, a, s, "Look at the changes", diff)
	tt.Frame()
	if !tt.HasText(fmt.Sprintf("#%d Jun · Diff", s.ID)) {
		t.Fatalf("no tag in %v", tt.Texts())
	}
	diffs := func() int {
		count := 0
		for _, r := range a.state.CurrentPerspective().Columns {
			for _, v := range r.Views {
				if v.Diff != nil {
					count++
				}
			}
		}
		return count
	}
	for range 2 {
		if err := tt.Click("Look at the changes"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.errorOpen || diffs() != 1 {
			t.Fatalf("%d Diffs, error %q", diffs(), a.errorMessage)
		}
	}
}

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

func TestTheOldMessagesFileGoes(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	old := writeFile(t, filepath.Join(filepath.Dir(config), "messages.jsonl"))
	removeOldMessages(config)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	removeOldMessages(config) // nothing to remove is fine
}

func TestHiddenMessagesKeepComing(t *testing.T) {
	a, tt, sessions := agentsApp(t)
	a.state.GlobalVisible = true
	tt.Frame()
	say(t, a, sessions[0], "Before hiding")
	tt.Frame()
	menu(t, tt, a, a.state.Global, "Messages")
	tt.Frame()
	if tt.HasText("Before hiding") {
		t.Fatal("hidden messages show")
	}
	if !tt.Focused(a.title(a.globalOf(layout.ViewAgents))) {
		t.Fatal("the focus did not come back to Global")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(path, a.state); err != nil {
		t.Fatal(err)
	}
	if s, err := config.Load(path); err != nil || s.Global.Views[slices.IndexFunc(s.Global.Views, func(v *layout.View) bool { return v.Kind == layout.ViewMessages })].Show {
		t.Fatalf("restored %v: %v", s, err)
	}

	say(t, a, sessions[0], "While hidden")
	menu(t, tt, a, a.state.Global, "Messages")
	tt.Frame()
	if !tt.HasText("Before hiding") || !tt.HasText("While hidden") {
		t.Fatalf("Global shows %v", tt.Texts())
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

func deleteMessage(a *app, from []int, id uint64) tool.Response {
	return a.uiAnswers(tool.Request{Op: tool.OpDeleteMessage, Message: id}, from)[tool.OpDeleteMessage]()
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
