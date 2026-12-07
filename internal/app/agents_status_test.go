package app

import (
	"io"
	"testing"

	"github.com/bencode/jun/internal/agent"
	ghostty "github.com/egoist/mygo/plugins/terminal"
)

// fedConn is a program that writes nothing: what its terminal shows is fed.
type fedConn struct{ *io.PipeReader }

func (fedConn) Write(b []byte) (int, error) { return len(b), nil }

// agy keeps a question on its screen while the user does not answer, and
// redraws it, a frame at a time, each in a synchronized update: a poll that
// reads the screen in the middle of one must not tell the agent stopped
// waiting.
func TestStatusIsNotReadOffAHalfDrawnFrame(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	term, err := ghostty.New(ghostty.Options{Conn: fedConn{r}, ResizeByConn: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(80, 12)
	read := func(was, want agent.Status) {
		t.Helper()
		if got := readStatus(agent.Agy, term, was); got != want {
			t.Fatalf("%s, want %s:\n%s", got, want, term.Text())
		}
	}

	// What agy 1.5.25 showed, asking to run a command.
	question := "Run this command?\r\n> 1. Yes, run command\r\n  2. No, cancel\r\n\r\n" +
		"  ↑/↓ Navigate · tab Amend · ctrl+g edit/expand command · ctrl+r Review\r\n" +
		"esc to cancel                                         auto · Gemini 4 Neon · high"
	term.Feed([]byte(question))
	read("", agent.Waiting)
	// It redraws it: back to its top, erase below, write it again.
	term.Feed([]byte("\x1b[?2026h\x1b[5A\r\x1b[J● Running (sh -c ...)\r\n"))
	read(agent.Waiting, agent.Waiting)
	term.Feed([]byte(question + "\x1b[?2026l"))
	read(agent.Waiting, agent.Waiting)
	// Answered, it shows its input box: a frame drawn whole is read.
	term.Feed([]byte("\x1b[?2026h\x1b[2J\x1b[H● Ran (xcrun devicectl ...)\r\n───\r\n>\r\n───\r\n? for shortcuts\x1b[?2026l"))
	read(agent.Waiting, agent.Idle)
}
