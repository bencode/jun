package app

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/messages"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// message is what a terminal told the user, kept across runs as
// messages.Message.
type message struct {
	ID      uint64
	Time    time.Time
	Kind    tool.MessageKind
	Title   string
	Text    string
	From    string          // the sender's role, if its terminal is one
	Project *layout.Project // the link's, told when it came; a pointer, as a project's name may change
	Link    *tool.Target    // where it takes the user; none for plain news
	Task    int             // the task it is about, if any
	Replies []tool.Reply    // what was added later, the oldest first
	Whole   bool            // a long text and all the replies show
}

// removeOldMessages deletes the file earlier versions kept messages in.
func removeOldMessages(configPath string) {
	if configPath == "" {
		return
	}
	err := os.Remove(filepath.Join(filepath.Dir(configPath), "messages.jsonl"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("Jun: %v", err)
	}
}

// toolMessage keeps a message, refusing one whose link leads nowhere, and
// returns its ID. It changes nothing the user works on, so any terminal may
// send one. A link to a terminal whose name is a role is kept as the role,
// which outlives the terminal; the sender is its terminal's role.
func (a *app) toolMessage(req tool.Request, callers []int) (uint64, error) {
	if strings.TrimSpace(req.Title+req.Text) == "" || len(req.Text) > tool.MaxMessage || len(req.Title) > tool.MaxTitle {
		return 0, fmt.Errorf("a title of at most %d bytes or a text of at most %d, not blank", tool.MaxTitle, tool.MaxMessage)
	}
	kind := cmp.Or(req.Kind, tool.MessageInfo)
	if !slices.Contains(tool.MessageKinds, kind) {
		return 0, fmt.Errorf("no kind %q", kind)
	}
	caller, err := a.toolCaller(callers, req.Caller)
	if err != nil {
		return 0, err
	}
	var project *layout.Project
	target := a.messageTarget(req.Target)
	if target != nil {
		link, ok := messageLinks[target.Kind]
		if !ok {
			return 0, fmt.Errorf("a message cannot link to %s", target.Kind)
		}
		var err error
		if project, err = link.project(a, *target, a.project(a.terminals.Get(caller).ProjectName)); err != nil {
			return 0, err
		}
	}
	if err := a.checkTask(req.Task); err != nil {
		return 0, err
	}
	var from string
	if r, ok := a.terminalRole(a.roles, caller); ok {
		from = r.Name
	}
	return a.appendMessage(message{Time: time.Now(), Kind: kind, Title: req.Title, Text: req.Text, From: from,
		Project: project, Link: target, Task: req.Task})
}

// postSystemMessage adds a Jun-originated message (no caller terminal) and
// persists it. Link is normalized via messageTarget when non-nil.
func (a *app) postSystemMessage(kind tool.MessageKind, title, text string, project *layout.Project, link *tool.Target) (uint64, error) {
	id, err := a.appendMessage(message{
		Time:    time.Now(),
		Kind:    cmp.Or(kind, tool.MessageInfo),
		Title:   title,
		Text:    text,
		Project: project,
		Link:    a.messageTarget(link),
	})
	if err == nil && a.window != nil {
		a.window.Invalidate()
	}
	return id, err
}

func (a *app) appendMessage(m message) (uint64, error) {
	m.ID = a.lastMessage + 1
	if err := a.setMessages(append(slices.Clone(a.messages), m), m.ID); err != nil {
		return 0, err
	}
	return m.ID, nil
}

// messageTarget is what a message links to, as it is kept: a terminal
// whose name is a role as that role, and a role by its own name.
func (a *app) messageTarget(t *tool.Target) *tool.Target {
	if t == nil {
		return nil
	}
	r, ok := roles.Role{}, false
	if t.Kind == tool.TargetTerminal {
		r, ok = a.terminalRole(a.roles, terminal.ID(t.ID))
	} else if t.Kind == tool.TargetRole {
		r, ok = a.roles.Named(t.Name)
	}
	if !ok {
		return t
	}
	return &tool.Target{Kind: tool.TargetRole, Name: r.Name}
}

// toolUpdateMessage changes a message's kind or task, adds a reply, or any
// of them. A reply is news, so the message moves to the top; the rest alone
// leave it there.
func (a *app) toolUpdateMessage(req tool.Request, callers []int) error {
	if _, err := a.toolCaller(callers, req.Caller); err != nil {
		return err
	}
	if req.Kind != "" && !slices.Contains(tool.MessageKinds, req.Kind) {
		return fmt.Errorf("no kind %q", req.Kind)
	}
	if len(req.Text) > tool.MaxMessage || req.Kind == "" && req.Task == 0 && strings.TrimSpace(req.Text) == "" {
		return fmt.Errorf("a kind, a task or a text of at most %d bytes, not blank", tool.MaxMessage)
	}
	if err := a.checkTask(req.Task); err != nil {
		return err
	}
	i := slices.IndexFunc(a.messages, func(m message) bool { return m.ID == req.Message })
	if i < 0 {
		return fmt.Errorf("no message %d", req.Message)
	}
	next, m := slices.Clone(a.messages), a.messages[i]
	m.Kind, m.Task = cmp.Or(req.Kind, m.Kind), cmp.Or(req.Task, m.Task)
	if strings.TrimSpace(req.Text) == "" {
		next[i] = m
		return a.setMessages(next, a.lastMessage)
	}
	m.Replies = append(slices.Clone(m.Replies), tool.Reply{Time: time.Now(), Text: req.Text})
	m.Replies = m.Replies[max(0, len(m.Replies)-tool.MaxReplies):]
	return a.setMessages(append(slices.Delete(next, i, i+1), m), a.lastMessage)
}

// toolDeleteMessage takes a message out, one sent by mistake. Its number
// stays used. Its row chosen, the choice goes to the row below, or the one
// above past the last; the list follows any other.
func (a *app) toolDeleteMessage(req tool.Request, callers []int) error {
	if _, err := a.toolCaller(callers, req.Caller); err != nil {
		return err
	}
	id := req.Message
	i := slices.IndexFunc(a.messages, func(m message) bool { return m.ID == id })
	if i < 0 {
		return fmt.Errorf("no message %d", id)
	}
	selected := a.messageSelected
	if id == a.messageSelected {
		selected = 0
		if len(a.messages) > 1 {
			rows := a.messageRows()
			row := slices.IndexFunc(rows, func(m message) bool { return m.ID == id })
			if row+1 < len(rows) {
				selected = rows[row+1].ID
			} else {
				selected = rows[row-1].ID
			}
		}
	}
	if err := a.setMessages(slices.Delete(slices.Clone(a.messages), i, i+1), a.lastMessage); err != nil {
		return err
	}
	a.messageSelected = selected
	return nil
}

// checkTask tells whether the task a message is about is there: none is.
func (a *app) checkTask(id int) error {
	if _, ok := a.goals.Task(id); id != 0 && !ok {
		return fmt.Errorf("no task T%d", id)
	}
	return nil
}

// toolMessages lists the messages as the view does, the latest first.
func (a *app) toolMessages() []tool.Message {
	list := make([]tool.Message, 0, len(a.messages))
	for _, m := range slices.Backward(a.messages) {
		item := tool.Message{ID: m.ID, Time: m.Time, Kind: m.Kind, Title: m.Title, Text: m.Text, From: m.From, Task: m.Task, Replies: m.Replies}
		if m.Project != nil {
			item.Project = m.Project.Name
		}
		if m.Link != nil {
			item.Link = m.Link.String()
		}
		list = append(list, item)
	}
	return list
}

// setMessageWhole shows a long text whole, or folds it. A row folding
// shrinks under the list's place in it, so the list goes back to the row.
func (a *app) setMessageWhole(id uint64, whole bool) {
	i := slices.IndexFunc(a.messages, func(m message) bool { return m.ID == id })
	if i < 0 {
		return
	}
	a.messages[i].Whole = whole
	if !whole {
		a.messagesList.ScrollIntoView(slices.IndexFunc(a.messageRows(), func(m message) bool { return m.ID == id }))
	}
}

// forYou tells whether the message waits on the user: a question, or a
// warning.
func forYou(m message) bool { return messages.Open(m.Kind) }

// messageUrgency is how soon the user should see a message of the kind: a
// question, then a warning, then the rest.
var messageUrgency = map[tool.MessageKind]int{tool.MessageAsk: 0, tool.MessageWarn: 1}

// messageRows is the messages as Messages lists them: those for the user
// first, a question before a warning; then the latest active first, as a
// reply moves its message to the end of a.messages.
func (a *app) messageRows() []message {
	rows := slices.Clone(a.messages)
	slices.Reverse(rows)
	urgency := func(m message) int {
		if u, ok := messageUrgency[m.Kind]; ok {
			return u
		}
		return len(messageUrgency)
	}
	slices.SortStableFunc(rows, func(x, y message) int { return urgency(x) - urgency(y) })
	return rows
}

// forYouCount counts the messages that wait on the user.
func (a *app) forYouCount() int {
	n := 0
	for _, m := range a.messages {
		if forYou(m) {
			n++
		}
	}
	return n
}

// closeTaskMessages makes the messages about the task that wait on the user
// done, once it ends or goes: what they asked is settled. They keep their
// place among the done, with no reply to move them.
func (a *app) closeTaskMessages(task int) error {
	next, changed := slices.Clone(a.messages), false
	for i, m := range next {
		if m.Task == task && forYou(m) {
			next[i].Kind, changed = tool.MessageDone, true
		}
	}
	if !changed {
		return nil
	}
	return a.setMessages(next, a.lastMessage)
}

// messageLive tells whether the message still leads somewhere.
func (a *app) messageLive(m message) bool {
	return m.Link != nil && messageLinks[m.Link.Kind].live(a, m)
}

// openMessage takes the user to what the message links to. With reveal, a
// terminal shows in its tab even when an agent runs in it.
func (a *app) openMessage(m message, reveal bool) {
	a.report(messageLinks[m.Link.Kind].show(a, *m.Link, m.Project, reveal))
}
