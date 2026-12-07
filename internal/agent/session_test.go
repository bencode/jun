package agent

import (
	"errors"
	"testing"
	"time"
)

func TestClaudeSessionIsTheOneItsProcessFileNames(t *testing.T) {
	started := time.UnixMilli(1796609728000)
	file := []byte(`{"pid":69026,"sessionId":"9b5b13f7-c8a0-4214-90a2-52a55517f892","cwd":"/w","startedAt":1796609729889,"status":"busy"}`)
	if id, err := claudeSession(file, 69026, started); err != nil || id != "9b5b13f7-c8a0-4214-90a2-52a55517f892" {
		t.Fatalf("its file: %q %v", id, err)
	}
	// Another pid's, one an ended process left before this one took its
	// pid, and one that is no file of Claude Code's are none.
	for name, c := range map[string]struct {
		file    string
		started time.Time
	}{
		"another pid's":   {`{"pid":1,"sessionId":"s1","startedAt":1796609729889}`, started},
		"left before":     {`{"pid":69026,"sessionId":"s1","startedAt":1796600000000}`, started},
		"with no session": {`{"pid":69026,"startedAt":1796609729889}`, started},
		"no JSON":         {`not json`, started},
	} {
		if id, err := claudeSession([]byte(c.file), 69026, c.started); err == nil {
			t.Errorf("%s: took %q", name, id)
		}
	}
}

func TestAgySessionIsTheOneDirectoryItKeepsOpen(t *testing.T) {
	dir := "/u/.gemini/antigravity-cli"
	open := []string{dir + "/conversations", dir + "/history.jsonl", "/u/.gemini/antigravity-cli-old/brain/x",
		dir + "/brain/8d7964c2-64a0-4f30-b94e-02e2a39c3085", dir + "/brain/8d7964c2-64a0-4f30-b94e-02e2a39c3085/scratch"}
	if id, err := agySession(open, dir); err != nil || id != "8d7964c2-64a0-4f30-b94e-02e2a39c3085" {
		t.Fatalf("one: %q %v", id, err)
	}
	if _, err := agySession(open[:3], dir); !errors.Is(err, ErrNoSession) {
		t.Fatalf("none yet: %v", err)
	}
	if id, err := agySession(append(open, dir+"/brain/61f997d1-bc0e-46be-9b37-7bfde8edd4f2"), dir); err == nil {
		t.Fatalf("two taken as %q", id)
	}
}

func TestLeaderIsTheAgentLeadingTheForeground(t *testing.T) {
	out := "69020 69020 69026 ttys147 -zsh\n69026 69026 69026 ttys147 /Users/u/.local/bin/claude\n70001 70001 70001 ttys150 agy\n"
	if pid, err := leaderIn(out, "ttys147", Claude); err != nil || pid != 69026 {
		t.Fatalf("claude: %d %v", pid, err)
	}
	if _, err := leaderIn(out, "ttys147", Agy); err == nil {
		t.Fatal("another agent's taken")
	}
	if _, err := leaderIn(out, "ttys151", Agy); err == nil {
		t.Fatal("a terminal with none taken")
	}
}
