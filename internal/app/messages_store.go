package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/messages"
)

// restoreMessages reads the messages kept beside the configuration, and
// retires those whose time is over. Ones that cannot be read are not
// written either: messages then last while Jun runs.
func (a *app) restoreMessages(configPath string) {
	path := messages.Path(configPath)
	book, err := messages.Load(path)
	if err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Messages could not be loaded; they are not kept for this session",
			"消息无法加载；本次运行不保存消息"), err))
		return
	}
	a.messagesPath = path
	if err := a.setMessages(mapped(book.Messages, a.restoredMessage), book.Last); err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Messages", "消息"), err))
	}
}

// setMessages keeps the messages, with the last ID given, once those whose
// time is over go to the archive: the file is replaced whole, so one not
// written leaves the messages as they were.
func (a *app) setMessages(next []message, last uint64) error {
	book, retired := messages.Retire(messages.Book{Last: last, Messages: mapped(next, storedMessage)}, time.Now())
	if a.messagesPath != "" {
		if err := messages.Archive(a.messagesPath, retired); err != nil {
			return err
		}
		if err := messages.Save(a.messagesPath, book); err != nil {
			return err
		}
	}
	kept := map[uint64]bool{}
	for _, m := range book.Messages {
		kept[m.ID] = true
	}
	a.messages = slices.DeleteFunc(next, func(m message) bool { return !kept[m.ID] })
	a.lastMessage = last
	return nil
}

// storedMessage is the message as it is kept: a link that ends with the
// run is not.
func storedMessage(m message) messages.Message {
	s := messages.Message{ID: m.ID, Time: m.Time, Kind: m.Kind, Title: m.Title, Text: m.Text, From: m.From,
		Task: m.Task, Replies: m.Replies}
	if m.Project != nil {
		s.Project = m.Project.Name
	}
	if m.Link != nil && messages.Lasts(m.Link.Kind) {
		s.Link = m.Link
	}
	return s
}

// restoredMessage is the kept message as this run has it. A project no
// longer there keeps its name, in a project of none of the user's, for
// the message's link to lead nowhere.
func (a *app) restoredMessage(s messages.Message) message {
	m := message{ID: s.ID, Time: s.Time, Kind: s.Kind, Title: s.Title, Text: s.Text, From: s.From, Link: s.Link,
		Task: s.Task, Replies: s.Replies}
	if s.Project == "" {
		return m
	}
	i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return strings.EqualFold(p.Name, s.Project) })
	if i < 0 {
		m.Project = &layout.Project{Name: s.Project}
	} else {
		m.Project = a.state.Projects[i]
	}
	return m
}
