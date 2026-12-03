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
	"github.com/bencode/jun/internal/tool"
)

// messagesKept is how many messages Jun shows.
const messagesKept = 500

// message is what a terminal told the user. It lives as long as this run of
// Jun, as the terminals it links to do.
type message struct {
	ID      uint64
	Time    time.Time
	Kind    tool.MessageKind
	Title   string
	Text    string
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
// send one.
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
	if req.Target != nil {
		link, ok := messageLinks[req.Target.Kind]
		if !ok {
			return 0, fmt.Errorf("a message cannot link to %s", req.Target.Kind)
		}
		var err error
		if project, err = link.project(a, *req.Target, a.project(a.terminals.Get(caller).ProjectName)); err != nil {
			return 0, err
		}
	}
	if err := a.checkTask(req.Task); err != nil {
		return 0, err
	}
	a.lastMessage++
	a.messages = append(a.messages, message{ID: a.lastMessage, Time: time.Now(), Kind: kind, Title: req.Title,
		Text: req.Text, Project: project, Link: req.Target, Task: req.Task})
	a.messages = a.messages[max(0, len(a.messages)-messagesKept):]
	return a.lastMessage, nil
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
	m := a.messages[i]
	m.Kind, m.Task = cmp.Or(req.Kind, m.Kind), cmp.Or(req.Task, m.Task)
	if strings.TrimSpace(req.Text) == "" {
		a.messages[i] = m
		return nil
	}
	m.Replies = append(m.Replies, tool.Reply{Time: time.Now(), Text: req.Text})
	m.Replies = m.Replies[max(0, len(m.Replies)-tool.MaxReplies):]
	a.messages = append(slices.Delete(a.messages, i, i+1), m)
	return nil
}

// toolDeleteMessage takes a message out, as the user does in Messages.
func (a *app) toolDeleteMessage(req tool.Request, callers []int) error {
	if _, err := a.toolCaller(callers, req.Caller); err != nil {
		return err
	}
	if !a.deleteMessage(req.Message) {
		return fmt.Errorf("no message %d", req.Message)
	}
	return nil
}

// deleteMessage takes the message out, and reports whether there was one.
// Its number stays used. Its row chosen, the choice goes to the row below,
// or the one above past the last; the list follows any other.
func (a *app) deleteMessage(id uint64) bool {
	i := slices.IndexFunc(a.messages, func(m message) bool { return m.ID == id })
	if i < 0 {
		return false
	}
	if id == a.messageSelected {
		a.messageSelected = 0
		if len(a.messages) > 1 {
			rows := a.messageRows()
			row := slices.IndexFunc(rows, func(m message) bool { return m.ID == id })
			if row+1 < len(rows) {
				a.messageSelected = rows[row+1].ID
			} else {
				a.messageSelected = rows[row-1].ID
			}
		}
	}
	a.messages = slices.Delete(a.messages, i, i+1)
	return true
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
		item := tool.Message{ID: m.ID, Time: m.Time, Kind: m.Kind, Title: m.Title, Text: m.Text, Task: m.Task, Replies: m.Replies}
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
func forYou(m message) bool { return m.Kind == tool.MessageAsk || m.Kind == tool.MessageWarn }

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
// done, once it ends: what they asked is settled. They keep their place
// among the done, with no reply to move them.
func (a *app) closeTaskMessages(task int) {
	for i, m := range a.messages {
		if m.Task == task && forYou(m) {
			a.messages[i].Kind = tool.MessageDone
		}
	}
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
