package tool

import (
	"bytes"
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestWatchPrintsEventsUntilJunCloses(t *testing.T) {
	path := socketPath(t)
	events := make(chan Event, 2)
	canceled := make(chan struct{})
	s, err := Start(path, nil, func() (<-chan Event, func()) { return events, func() { close(canceled) } })
	if err != nil {
		t.Fatal(err)
	}
	events <- Event{ID: 3, Project: "Jun", Agent: "claude", Title: "Fix", To: "working"}
	events <- Event{ID: 3, Project: "Jun", Agent: "claude", Title: "Fix", From: "working", To: "waiting"}

	stdout := lineWriter{lines: make(chan string, 2)}
	code := make(chan int, 1)
	go func() {
		code <- Main([]string{"watch"}, strings.NewReader(""), stdout, &bytes.Buffer{}, func(string) string { return path })
	}()
	// Each event arrives as it happens, not at the end.
	for _, want := range []string{`"from":""`, `"from":"working","to":"waiting"`} {
		if line := <-stdout.lines; !strings.Contains(line, want) {
			t.Fatalf("event %s, want %s", line, want)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := <-code; got != 1 {
		t.Fatalf("exit %d", got)
	}
	<-canceled
}

func TestWatchEndsForAReaderThatFellBehind(t *testing.T) {
	path := socketPath(t)
	events := make(chan Event)
	close(events)
	s, err := Start(path, nil, func() (<-chan Event, func()) { return events, func() {} })
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if code, out, stderr := run(path, "watch"); code != 1 || out != "" || !strings.Contains(stderr, "the watch ended") {
		t.Fatalf("exit %d, %q, %q", code, out, stderr)
	}
}

type lineWriter struct{ lines chan string }

func (w lineWriter) Write(p []byte) (int, error) {
	w.lines <- string(p)
	return len(p), nil
}

func TestStartReplacesAStaleSocket(t *testing.T) {
	path := socketPath(t)
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false) // as a Jun that crashed leaves it
	if err := stale.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Start(path, func(Request, []int) Response { return Response{} }, nil)
	if err != nil {
		t.Fatalf("stale socket: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Close left the socket: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(path, nil, nil); err == nil {
		t.Fatal("Start replaced a file that is no socket")
	}
}

func TestAncestry(t *testing.T) {
	table := map[int]int{40: 30, 30: 20, 20: 1, 7: 8, 8: 7}
	parent := func(pid int) (int, error) {
		if p, ok := table[pid]; ok {
			return p, nil
		}
		return 0, errors.New("no such process")
	}
	if chain, err := ancestry(40, parent); err != nil || !reflect.DeepEqual(chain, []int{40, 30, 20}) {
		t.Fatalf("chain %v %v", chain, err)
	}
	if _, err := ancestry(50, parent); err == nil {
		t.Fatal("a process gone should fail")
	}
	if _, err := ancestry(7, parent); err == nil {
		t.Fatal("a cycle should fail")
	}
}
