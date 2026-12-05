package history

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Antigravity CLI keeps workspace links in history.jsonl, session titles in
// annotations/<ID>.pbtxt, and transcripts in
// brain/<ID>/.system_generated/logs/transcript.jsonl under its app data
// directory.
var agyKind = kind{name: "agy", home: agyHome, list: agyList, read: agyRead, resume: agyResume}

// agyHome is the app data directory Antigravity CLI uses by default:
// ANTIGRAVITY_APP_DATA_DIR's, else ~/.gemini/antigravity-cli.
func agyHome() (string, error) {
	return home("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(".gemini", "antigravity-cli"))
}

// agyResume resumes the session from its app data directory, its Home or
// else its transcript path: with the directory's command if configured;
// else with agy, prefixed with ANTIGRAVITY_APP_DATA_DIR when not the
// default directory.
func agyResume(s Session, commands map[string]string) string {
	root := s.Home
	if root == "" && s.Path != "" {
		// <root>/brain/<id>/.system_generated/logs/transcript.jsonl
		root = filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(s.Path)))))
	}
	if root != "" {
		root = filepath.Clean(root)
	}
	if command := commands[root]; root != "" && command != "" {
		return command + " --resume " + s.ID
	}
	command := "agy --resume " + s.ID
	if def, err := agyHome(); root == "" || err == nil && filepath.Clean(def) == root {
		return command
	}
	return "ANTIGRAVITY_APP_DATA_DIR=" + shellQuote(root) + " " + command
}

type agyHistoryEntry struct {
	ConversationID string `json:"conversationId"`
	Workspace      string `json:"workspace"`
}

type agyRecord struct {
	Type      string            `json:"type"`
	Source    string            `json:"source"`
	Content   string            `json:"content"`
	CreatedAt time.Time         `json:"created_at"`
	ToolCalls []json.RawMessage `json:"tool_calls"`
}

func agyList(root string, dirs []string, c *cache) ([]Session, error) {
	workspaces, err := agyWorkspaces(filepath.Join(root, "history.jsonl"))
	if err != nil {
		return nil, err
	}
	var sessions []Session
	for id, cwd := range workspaces {
		if !ValidID(id) || !within(cwd, dirs) {
			continue
		}
		path := filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl")
		info, err := os.Stat(path)
		if notInstalled(err) {
			continue
		}
		if err != nil {
			return sessions, err
		}
		s, ok, err := c.summary(path, info, func() (Session, bool, error) { return agySummary(path, id) })
		if err != nil {
			return sessions, err
		}
		if !ok {
			continue
		}
		s.CWD = cwd
		if title := agyAnnotationTitle(root, id); title != "" {
			s.Title = title
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// agyWorkspaces maps each conversationId in history.jsonl to its latest
// non-empty workspace.
func agyWorkspaces(path string) (map[string]string, error) {
	workspaces := map[string]string{}
	err := eachLine(path, func(line []byte) {
		var e agyHistoryEntry
		if json.Unmarshal(line, &e) == nil && e.ConversationID != "" && e.Workspace != "" {
			workspaces[e.ConversationID] = e.Workspace
		}
	})
	if notInstalled(err) {
		return workspaces, nil
	}
	return workspaces, err
}

// agyAnnotationTitle reads the title field from annotations/<id>.pbtxt.
func agyAnnotationTitle(root, id string) string {
	data, err := os.ReadFile(filepath.Join(root, "annotations", id+".pbtxt"))
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "title:")
		if !ok {
			continue
		}
		if title, err := strconv.Unquote(strings.TrimSpace(rest)); err == nil {
			return strings.TrimSpace(title)
		}
	}
	return ""
}

func agySummary(path, id string) (Session, bool, error) {
	s := Session{Agent: "agy", ID: id}
	err := head(path, func(line []byte) bool {
		var r agyRecord
		if json.Unmarshal(line, &r) != nil {
			return true
		}
		if s.Start.IsZero() && !r.CreatedAt.IsZero() {
			s.Start = r.CreatedAt
		}
		if prompt, ok := agyPrompt(r); ok && s.FirstPrompt == "" {
			s.FirstPrompt = prompt
		}
		return s.Start.IsZero() || s.FirstPrompt == ""
	})
	if err != nil {
		return Session{}, false, err
	}
	lines, err := tail(path)
	if err != nil {
		return Session{}, false, err
	}
	for _, line := range lines {
		var r agyRecord
		if json.Unmarshal(line, &r) != nil {
			continue
		}
		if s.Start.IsZero() && !r.CreatedAt.IsZero() {
			s.Start = r.CreatedAt
		}
		if prompt, ok := agyPrompt(r); ok {
			s.LastPrompt = prompt
		}
	}
	if s.FirstPrompt == "" && s.LastPrompt == "" {
		return s, false, nil // nothing was asked
	}
	s.Title = firstLine(cmp.Or(s.FirstPrompt, s.LastPrompt))
	return s, true, nil
}

// agyPrompt extracts the user's request text from an explicit USER_INPUT
// record, stripping the <USER_REQUEST> wrapper and trailing metadata tags.
func agyPrompt(r agyRecord) (string, bool) {
	if r.Type != "USER_INPUT" || r.Source != "USER_EXPLICIT" {
		return "", false
	}
	const openTag, closeTag = "<USER_REQUEST>", "</USER_REQUEST>"
	text := r.Content
	if i := strings.Index(text, openTag); i >= 0 {
		text = text[i+len(openTag):]
		if j := strings.LastIndex(text, closeTag); j >= 0 {
			text = text[:j]
		}
	} else if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return "", false
	}
	text = strings.TrimSpace(text)
	return text, text != ""
}

func agyRead(path string) ([]Message, error) {
	var messages []Message
	steps := 0
	err := eachLine(path, func(line []byte) {
		var r agyRecord
		if json.Unmarshal(line, &r) != nil {
			return
		}
		if prompt, ok := agyPrompt(r); ok {
			messages = append(messages, Message{User: true, Text: prompt, Steps: steps})
			steps = 0
			return
		}
		if r.Type != "PLANNER_RESPONSE" {
			return
		}
		if strings.TrimSpace(r.Content) != "" {
			messages = append(messages, Message{Text: r.Content, Steps: steps})
			steps = 0
		}
		steps += len(r.ToolCalls)
	})
	return messages, err
}
