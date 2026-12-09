package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

func TestLoopsSaveOnCreateAndRemoveOnCancel(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	caller, _, _ := testTerminals(t, a)
	t.Setenv("SHELL", "/bin/sh")
	dir := a.state.CurrentProject().CWD

	configPath := filepath.Join(t.TempDir(), "config.json")
	a.restoreLoops(configPath)
	file := loopsPath(configPath)

	id, err := a.toolLoop(tool.Request{Op: tool.OpLoop, Command: "echo persisted", Dir: dir, Every: time.Minute}, shellOf(t, caller))
	if err != nil {
		t.Fatal(err)
	}
	s := a.terminals.Get(id)
	eventually(t, "loop first run", func() bool { return strings.Contains(s.Terminal.Text(), "\npersisted") })

	saved, err := loadLoops(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0] != (storedLoop{Every: "1m", Command: "echo persisted", Project: "Jun", Dir: dir}) {
		t.Fatalf("saved loops = %+v", saved)
	}

	if err := a.toolCancelLoop(id); err != nil {
		t.Fatal(err)
	}
	eventually(t, "loop to end", s.Exited)
	a.reapExitedTerminals(0)

	saved, err = loadLoops(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 0 {
		t.Fatalf("after cancel loops.json = %+v, want empty", saved)
	}
}

func TestRestoreLoopsStartsMatchingAndKeepsMissingProject(t *testing.T) {
	a, tt := testApp(t)
	tt.Frame()
	t.Setenv("SHELL", "/bin/sh")
	dir := a.state.CurrentProject().CWD

	configPath := filepath.Join(t.TempDir(), "config.json")
	file := loopsPath(configPath)
	raw := `[
  {"every": "1m", "command": "echo back", "project": "Jun", "dir": "` + dir + `"},
  {"every": "5m", "command": "echo orphan", "project": "MissingProject", "dir": ""}
]
`
	if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	a.restoreLoops(configPath)
	running := a.toolLoops()
	if len(running) != 1 || running[0].Project != "Jun" || running[0].Dir != dir || running[0].Command != "echo back" || running[0].Every != "1m" {
		t.Fatalf("restored loops = %+v", running)
	}
	s := a.terminals.Get(terminal.ID(running[0].ID))
	eventually(t, "restored loop first run", func() bool { return strings.Contains(s.Terminal.Text(), "\nback") })
	if !a.errorOpen || !strings.Contains(a.errorMessage, "MissingProject") {
		t.Fatalf("missing project not reported: open=%v msg=%q", a.errorOpen, a.errorMessage)
	}
	// Missing project entry stays in loops.json even after cancelling the running loop.
	if err := a.toolCancelLoop(s.ID); err != nil {
		t.Fatal(err)
	}
	kept, err := loadLoops(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0].Project != "MissingProject" || kept[0].Command != "echo orphan" {
		t.Fatalf("missing project entry lost from loops.json: %+v", kept)
	}
}
