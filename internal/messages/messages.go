// Package messages keeps what agents told the user across Jun's runs.
// What waits on the user stays until it is settled; a settled message
// lasts a week, and the latest KeepSettled at most, then goes to an
// archive no run reads.
package messages

import (
	"fmt"
	"slices"
	"time"

	"github.com/bencode/jun/internal/tool"
)

const (
	KeepFor     = 7 * 24 * time.Hour // how long a settled message stays, from its last activity
	KeepSettled = 500                // the settled messages that stay at most, the latest
)

// Message is a message as it is kept. Its links are those that last:
// terminals end with the run, so a link to one is not kept.
type Message struct {
	ID      uint64           `json:"id"`
	Time    time.Time        `json:"time"`
	Kind    tool.MessageKind `json:"kind"`
	Title   string           `json:"title,omitempty"`
	Text    string           `json:"text,omitempty"`
	From    string           `json:"from,omitempty"`    // the sender's role, by name
	Project string           `json:"project,omitempty"` // by name
	Link    *tool.Target     `json:"link,omitempty"`
	Task    int              `json:"task,omitempty"`
	Replies []tool.Reply     `json:"replies,omitempty"` // the oldest first
}

// Book is the messages, the least recently active first. The last ID
// given never goes back, so an ID is one message's for good.
type Book struct {
	Last     uint64
	Messages []Message
}

// Lasts tells whether a link of the kind outlives the run.
func Lasts(kind tool.TargetKind) bool {
	return kind == tool.TargetRole || kind == tool.TargetFile || kind == tool.TargetProject
}

// Open tells whether a message of the kind waits on the user: a question,
// or a warning.
func Open(kind tool.MessageKind) bool { return kind == tool.MessageAsk || kind == tool.MessageWarn }

// Active is when the message last changed: it came, or the latest reply.
func Active(m Message) time.Time {
	at := m.Time
	for _, r := range m.Replies {
		if r.Time.After(at) {
			at = r.Time
		}
	}
	return at
}

// Retire splits the book into the messages that stay and those whose time
// is over: settled, and active over KeepFor ago or past the latest
// KeepSettled. Both keep their order.
func Retire(b Book, now time.Time) (Book, []Message) {
	settled := slices.DeleteFunc(slices.Clone(b.Messages), func(m Message) bool { return Open(m.Kind) })
	slices.SortStableFunc(settled, func(x, y Message) int { return Active(y).Compare(Active(x)) })
	over := map[uint64]bool{}
	for i, m := range settled {
		if i >= KeepSettled || now.Sub(Active(m)) > KeepFor {
			over[m.ID] = true
		}
	}
	var kept, retired []Message
	for _, m := range b.Messages {
		if over[m.ID] {
			retired = append(retired, m)
		} else {
			kept = append(kept, m)
		}
	}
	return Book{Last: b.Last, Messages: kept}, retired
}

// Check tells what is wrong with the book, if anything: IDs are each one
// message's and none past the last given; kinds are known; links last.
func Check(b Book) error {
	seen := map[uint64]bool{}
	for _, m := range b.Messages {
		if m.ID < 1 || m.ID > b.Last || seen[m.ID] {
			return fmt.Errorf("message %d: ID is not its own, from 1 to the last given, %d", m.ID, b.Last)
		}
		seen[m.ID] = true
		if !slices.Contains(tool.MessageKinds, m.Kind) {
			return fmt.Errorf("message M%d: no kind %q", m.ID, m.Kind)
		}
		if m.Link != nil && !Lasts(m.Link.Kind) {
			return fmt.Errorf("message M%d: a link to %s does not last", m.ID, m.Link.Kind)
		}
	}
	return nil
}
