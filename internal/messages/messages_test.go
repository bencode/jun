package messages

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/bencode/jun/internal/tool"
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)

func ids(ms []Message) []uint64 {
	var out []uint64
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// What waits on the user stays however old; a settled message goes past a
// week from its last reply, or past the latest KeepSettled.
func TestRetireKeepsWhatWaits(t *testing.T) {
	old := now.Add(-KeepFor - time.Hour)
	b := Book{Last: 5, Messages: []Message{
		{ID: 1, Time: old, Kind: tool.MessageAsk},
		{ID: 2, Time: old, Kind: tool.MessageWarn},
		{ID: 3, Time: old, Kind: tool.MessageDone},
		{ID: 4, Time: old, Kind: tool.MessageInfo, Replies: []tool.Reply{{Time: now.Add(-time.Hour), Text: "more"}}},
		{ID: 5, Time: now, Kind: tool.MessageInfo},
	}}
	kept, retired := Retire(b, now)
	if !slices.Equal(ids(kept.Messages), []uint64{1, 2, 4, 5}) || !slices.Equal(ids(retired), []uint64{3}) || kept.Last != 5 {
		t.Fatalf("kept %v, retired %v", ids(kept.Messages), ids(retired))
	}

	b = Book{Last: KeepSettled + 2}
	b.Messages = append(b.Messages, Message{ID: 1, Time: now.Add(-time.Hour), Kind: tool.MessageAsk})
	for i := range KeepSettled + 1 {
		b.Messages = append(b.Messages, Message{ID: uint64(i + 2), Time: now.Add(time.Duration(i-KeepSettled) * time.Second), Kind: tool.MessageDone})
	}
	kept, retired = Retire(b, now)
	if len(kept.Messages) != KeepSettled+1 || kept.Messages[0].ID != 1 || !slices.Equal(ids(retired), []uint64{2}) {
		t.Fatalf("kept %d from M%d, retired %v", len(kept.Messages), kept.Messages[0].ID, ids(retired))
	}
}

// A book saved reads back the same; a file Jun does not know, or with a
// link that ends with the run, is an error.
func TestMessagesReadBackAsSaved(t *testing.T) {
	path := Path(filepath.Join(t.TempDir(), "config.json"))
	if b, err := Load(path); err != nil || b.Last != 0 || b.Messages != nil {
		t.Fatalf("no file: %+v, %v", b, err)
	}
	b := Book{Last: 3, Messages: []Message{
		{ID: 1, Time: now.UTC(), Kind: tool.MessageAsk, Title: "Open a PR?", From: "达芬奇", Project: "Jun",
			Link: &tool.Target{Kind: tool.TargetRole, Name: "费曼"}, Task: 4, Replies: []tool.Reply{{Time: now.UTC(), Text: "Still"}}},
		{ID: 3, Time: now.UTC(), Kind: tool.MessageInfo, Text: "News"},
	}}
	if err := Save(path, b); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("read %+v, %v", got, err)
	}
	b.Messages[1].Link = &tool.Target{Kind: tool.TargetTerminal, ID: 7}
	if err := Save(path, b); err == nil {
		t.Fatal("a link to a terminal kept")
	}
	if err := os.WriteFile(path, []byte(`{"version": 2, "lastMessage": 0, "messages": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("version 2 read")
	}
}

// Retired messages go to the file of the month each was last active,
// added to what is there.
func TestArchiveAddsByMonth(t *testing.T) {
	path := Path(filepath.Join(t.TempDir(), "config.json"))
	november := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	for _, batch := range [][]Message{
		{{ID: 1, Time: november, Kind: tool.MessageDone}, {ID: 2, Time: november, Kind: tool.MessageInfo,
			Replies: []tool.Reply{{Time: now, Text: "later"}}}},
		{{ID: 3, Time: november, Kind: tool.MessageDone}},
	} {
		if err := Archive(path, batch); err != nil {
			t.Fatal(err)
		}
	}
	read := func(month string) []uint64 {
		t.Helper()
		f, err := os.Open(filepath.Join(filepath.Dir(path), "archive", "messages-"+month+".jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var got []uint64
		for scanner := bufio.NewScanner(f); scanner.Scan(); {
			var m Message
			if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			got = append(got, m.ID)
		}
		return got
	}
	if got := read("2026-11"); !slices.Equal(got, []uint64{1, 3}) {
		t.Fatalf("November: %v", got)
	}
	if got := read("2026-12"); !slices.Equal(got, []uint64{2}) {
		t.Fatalf("December: %v", got)
	}
}
