package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Session is an agent's session as its own commands' variables give it:
// its id, and the agent's directory when its variable sets one.
type Session struct {
	ID, Home string
}

// ErrNoSession is an agent that has no session yet: Antigravity CLI
// starts one with its first message.
var ErrNoSession = errors.New("no session yet")

// ErrUnknowable is an agent whose session Jun cannot tell from outside it.
var ErrUnknowable = errors.New("its session cannot be told from outside it")

// FindSession finds, from outside it, the session of the agent of the
// kind leading the foreground of the terminal: Claude Code by the file it
// keeps for its process, Antigravity CLI by the session directory it keeps
// open. Codex writes its sessions from a server it shares, and Pi keeps no
// file open: theirs are ErrUnknowable.
func FindSession(kind Kind, tty string) (Session, error) {
	if kind != Claude && kind != Agy {
		return Session{}, ErrUnknowable
	}
	pid, err := leader(tty, kind)
	if err != nil {
		return Session{}, err
	}
	env, err := environ(pid)
	if err != nil {
		return Session{}, fmt.Errorf("read the environment of process %d: %w", pid, err)
	}
	if kind == Claude {
		home := env["CLAUDE_CONFIG_DIR"]
		started, err := startTime(pid)
		if err != nil {
			return Session{}, fmt.Errorf("read the start of process %d: %w", pid, err)
		}
		file, err := os.ReadFile(filepath.Join(dataDir(home, ".claude"), "sessions", fmt.Sprint(pid)+".json"))
		if err != nil {
			return Session{}, err
		}
		id, err := claudeSession(file, pid, started)
		return Session{ID: id, Home: home}, err
	}
	home := env["ANTIGRAVITY_APP_DATA_DIR"]
	paths, err := openPaths(pid)
	if err != nil {
		return Session{}, fmt.Errorf("list the files of process %d: %w", pid, err)
	}
	id, err := agySession(paths, dataDir(home, filepath.Join(".gemini", "antigravity-cli")))
	return Session{ID: id, Home: home}, err
}

// dataDir is the agent's directory: its variable's, else the default in
// the user's home.
func dataDir(variable, fallback string) string {
	if variable != "" {
		return variable
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

// claudeSession reads the file Claude Code keeps for its process while it
// runs, sessions/<pid>.json in its directory: the session it is in. A file
// written before the process started is one an ended process left, whose
// pid this one took.
func claudeSession(file []byte, pid int, started time.Time) (string, error) {
	var f struct {
		PID       int    `json:"pid"`
		SessionID string `json:"sessionId"`
		StartedAt int64  `json:"startedAt"` // Unix milliseconds
	}
	if err := json.Unmarshal(file, &f); err != nil {
		return "", fmt.Errorf("read the file of Claude Code's process %d: %w", pid, err)
	}
	// Claude Code notes its start just after the process's: a second of
	// grace for the clocks.
	if f.PID != pid || f.SessionID == "" || time.UnixMilli(f.StartedAt).Before(started.Add(-time.Second)) {
		return "", fmt.Errorf("the file of Claude Code's process %d is another process's", pid)
	}
	return f.SessionID, nil
}

// parseEnviron reads an environment's entries, each a name, = and its
// value.
func parseEnviron(entries []string) map[string]string {
	env := map[string]string{}
	for _, e := range entries {
		if name, value, ok := strings.Cut(e, "="); ok && name != "" {
			env[name] = value
		}
	}
	return env
}

// agySession is the session of the directories under brain in the agent's
// directory that the process keeps open: Antigravity CLI keeps its
// session's open, from its first message.
func agySession(paths []string, dir string) (string, error) {
	var ids []string
	prefix := filepath.Join(dir, "brain") + string(filepath.Separator)
	for _, path := range paths {
		if rest, ok := strings.CutPrefix(filepath.Clean(path), prefix); ok {
			id, _, _ := strings.Cut(rest, string(filepath.Separator))
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	switch ids = slices.Compact(ids); len(ids) {
	case 0:
		return "", ErrNoSession
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("it keeps sessions %s open", strings.Join(ids, ", "))
	}
}
