package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

func deleteMessage(a *app, from []int, id uint64) tool.Response {
	return a.uiAnswers(tool.Request{Op: tool.OpDeleteMessage, Message: id}, from)[tool.OpDeleteMessage]()
}
