package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeLines writes records as a JSONL file, changed at mod.
func writeLines(t *testing.T, path string, mod time.Time, records ...any) {
	t.Helper()
	var b strings.Builder
	for _, r := range records {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

type m = map[string]any

func claudeUser(cwd, text string, extra m) m {
	r := m{"type": "user", "cwd": cwd, "gitBranch": "main", "timestamp": "2026-10-30T08:00:00Z", "message": m{"role": "user", "content": text}}
	for k, v := range extra {
		r[k] = v
	}
	return r
}

func claudeAssistant(blocks ...m) m {
	return m{"type": "assistant", "message": m{"role": "assistant", "content": blocks}}
}

func codexMetaLine(id, cwd string, extra m) m {
	p := m{"id": id, "cwd": cwd, "timestamp": "2026-10-30T09:00:00Z", "git": m{"branch": "feat/x"}, "base_instructions": strings.Repeat("x", 300<<10)}
	for k, v := range extra {
		p[k] = v
	}
	return m{"type": "session_meta", "payload": p}
}

func codexMessage(role, text string) m {
	kind := map[string]string{"user": "input_text", "assistant": "output_text"}[role]
	return m{"type": "response_item", "payload": m{"type": "message", "role": role, "content": []m{{"type": kind, "text": text}}}}
}

func piHeader(id, cwd string) m {
	return m{"type": "session", "version": 3, "id": id, "timestamp": "2026-10-30T10:00:00Z", "cwd": cwd}
}

// piEntry is an entry of a Pi session's tree; a message's content is its
// text, or its blocks.
func piEntry(id, parent, role string, content any) m {
	var parentID any
	if parent != "" {
		parentID = parent
	}
	if s, ok := content.(string); ok && role != "user" {
		content = []m{{"type": "text", "text": s}}
	}
	return m{"type": "message", "id": id, "parentId": parentID, "message": m{"role": role, "content": content}}
}

func agyUser(text string) m {
	return m{
		"source":     "USER_EXPLICIT",
		"type":       "USER_INPUT",
		"created_at": "2026-10-30T11:00:00Z",
		"content":    "<USER_REQUEST>\n" + text + "\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nnow\n</ADDITIONAL_METADATA>",
	}
}

func agyAssistant(text string, tools int) m {
	calls := make([]m, tools)
	for i := range calls {
		calls[i] = m{"name": "run_command"}
	}
	return m{"source": "MODEL", "type": "PLANNER_RESPONSE", "content": text, "tool_calls": calls}
}

// agentHomes points every agent at empty directories of the test's.
func agentHomes(t *testing.T) (claude, codex, pi, agy string) {
	t.Helper()
	claude, codex, pi, agy = t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", pi)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", agy)
	return claude, codex, pi, agy
}

func TestListFindsTheDirectoriesSessionsAndHidesOthers(t *testing.T) {
	claude, codex, pi, agy := agentHomes(t)
	project := "/work/jun"
	worktree := "/work/jun/priv/worktrees/x"
	day := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	folder := filepath.Join(claude, "projects", claudeEncode(project))
	writeLines(t, filepath.Join(folder, "c1.jsonl"), day.Add(3*time.Hour),
		m{"type": "permission-mode", "permissionMode": "auto"},
		claudeUser(project, "<command-name>/model</command-name>", nil),
		claudeUser(project, "Plan the sessions list", nil),
		m{"type": "ai-title", "aiTitle": "Sessions plan"},
		claudeUser(project, "Ship it", nil))
	writeLines(t, filepath.Join(claude, "projects", claudeEncode(worktree), "c2.jsonl"), day.Add(1*time.Hour),
		claudeUser(worktree, "Fix the zoom", nil))
	// Not listed: a subagent's, one where nothing was asked, another project's.
	writeLines(t, filepath.Join(folder, "c1", "subagents", "agent-1.jsonl"), day, claudeUser(project, "Look around", m{"isSidechain": true}))
	writeLines(t, filepath.Join(folder, "c3.jsonl"), day, claudeUser(project, "Caveat", m{"isMeta": true}))
	writeLines(t, filepath.Join(claude, "projects", claudeEncode("/work/junk"), "c4.jsonl"), day, claudeUser("/work/junk", "Other", nil))

	sessions := filepath.Join(codex, "sessions", "2026", "10", "30")
	writeLines(t, filepath.Join(sessions, "rollout-a-x1.jsonl"), day.Add(2*time.Hour),
		codexMetaLine("x1", worktree, nil),
		codexMessage("user", "# AGENTS.md instructions for /work/jun"),
		codexMessage("user", "<environment_context>cwd</environment_context>"),
		codexMessage("user", "Review the diff"),
		codexMessage("assistant", "Looks fine."))
	writeLines(t, filepath.Join(sessions, "rollout-b-x2.jsonl"), day,
		codexMetaLine("x2", project, m{"parent_thread_id": "x1", "source": m{"subagent": m{"other": "guardian"}}}),
		codexMessage("user", "Judge this"))
	writeLines(t, filepath.Join(codex, "session_index.jsonl"), day,
		m{"id": "x1", "thread_name": "Old name"}, m{"id": "x1", "thread_name": "Diff review"})

	writeLines(t, filepath.Join(pi, piEncode(worktree)+"--", "2026-10-30T10-00-00-000Z_p1.jsonl"), day.Add(30*time.Minute),
		piHeader("p1", worktree),
		m{"type": "model_change", "id": "a0", "parentId": nil, "provider": "x", "modelId": "y"},
		piEntry("a1", "a0", "system", ""),
		piEntry("a2", "a1", "user", "Check the tree"),
		piEntry("a3", "a2", "assistant", "Checked."),
		m{"type": "session_info", "id": "a4", "parentId": "a3", "name": "Tree check"},
		piEntry("a5", "a4", "user", []m{{"type": "text", "text": "And the docs"}}))
	// Not listed: a file that is no session, another project's.
	writeLines(t, filepath.Join(pi, piEncode(project)+"--", "notes.jsonl"), day, piEntry("b1", "", "user", "Hi"))
	writeLines(t, filepath.Join(pi, piEncode("/work/jun-x")+"--", "2026-10-30T10-00-00-000Z_p2.jsonl"), day,
		piHeader("p2", "/work/jun-x"), piEntry("b1", "", "user", "Other"))

	writeLines(t, filepath.Join(agy, "history.jsonl"), day,
		m{"display": "First without id", "workspace": project},
		m{"display": "Plan agy support", "workspace": worktree, "conversationId": "a1"},
		m{"display": "/model", "workspace": worktree, "conversationId": "a1", "type": "slash_command"},
		m{"display": "Untitled agy task", "workspace": project, "conversationId": "a2"},
		m{"display": "Other project", "workspace": "/work/junk", "conversationId": "a3"},
		m{"display": "Missing transcript", "workspace": project, "conversationId": "a4"},
		m{"display": "Empty session", "workspace": project, "conversationId": "a5"},
		m{"display": "Bad id", "workspace": project, "conversationId": "../escape"})
	if err := os.MkdirAll(filepath.Join(agy, "annotations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agy, "annotations", "a1.pbtxt"), []byte(`title:"Agy \"plan\""`), 0o644); err != nil {
		t.Fatal(err)
	}
	agyTranscript := func(id string) string {
		return filepath.Join(agy, "brain", id, ".system_generated", "logs", "transcript.jsonl")
	}
	writeLines(t, agyTranscript("a1"), day.Add(90*time.Minute),
		agyUser("Plan agy support"),
		agyAssistant("Done.", 0),
		agyUser("Ship agy"))
	writeLines(t, agyTranscript("a2"), day.Add(15*time.Minute),
		agyUser("Untitled agy task\nwith details"))
	writeLines(t, agyTranscript("a3"), day, agyUser("Other"))
	writeLines(t, agyTranscript("a5"), day, m{"source": "SYSTEM", "type": "USER_INPUT", "content": "<SYSTEM_MESSAGE>hi</SYSTEM_MESSAGE>"})

	var s Scanner
	got, err := s.List([]string{project, "/work/jun/"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(got))
	for i, session := range got {
		ids[i] = session.ID
	}
	if !slices.Equal(ids, []string{"c1", "x1", "a1", "c2", "p1", "a2"}) {
		t.Fatalf("listed %v, want the latest first, others hidden", ids)
	}
	c1, x1, a1, c2, p1, a2 := got[0], got[1], got[2], got[3], got[4], got[5]
	if c1.Title != "Sessions plan" || c1.FirstPrompt != "Plan the sessions list" || c1.LastPrompt != "Ship it" || c1.Branch != "main" {
		t.Fatalf("Claude session read as %+v", c1)
	}
	if x1.Agent != "codex" || x1.Title != "Diff review" || x1.FirstPrompt != "Review the diff" || x1.CWD != worktree || x1.Branch != "feat/x" {
		t.Fatalf("Codex session read as %+v", x1)
	}
	if a1.Agent != "agy" || a1.Title != `Agy "plan"` || a1.FirstPrompt != "Plan agy support" || a1.LastPrompt != "Ship agy" || a1.CWD != worktree || a1.Branch != "" {
		t.Fatalf("Agy session read as %+v", a1)
	}
	if p1.Agent != "pi" || p1.Title != "Tree check" || p1.FirstPrompt != "Check the tree" || p1.LastPrompt != "And the docs" || p1.CWD != worktree || p1.Branch != "" {
		t.Fatalf("Pi session read as %+v", p1)
	}
	if c2.Title != "Fix the zoom" || a2.Title != "Untitled agy task" {
		t.Fatalf("untitled sessions titled %q and %q, not by prompt", c2.Title, a2.Title)
	}

	// Read again only as files change; annotation titles still update on unchanged transcripts.
	writeLines(t, filepath.Join(folder, "c1.jsonl"), day.Add(5*time.Hour),
		claudeUser(project, "Plan the sessions list", nil), m{"type": "custom-title", "customTitle": "Renamed"})
	if err := os.WriteFile(filepath.Join(agy, "annotations", "a1.pbtxt"), []byte(`title:"Agy renamed"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err = s.List([]string{project}, nil); err != nil || got[0].Title != "Renamed" || got[2].Title != "Agy renamed" {
		t.Fatalf("changed sessions list as %+v, %v", got, err)
	}
}

func TestReadKeepsPromptsAndAnswersAndCountsSteps(t *testing.T) {
	claude, codex, pi, agy := agentHomes(t)
	day := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(claude, "projects", "-work", "c1.jsonl")
	writeLines(t, path, day,
		claudeUser("/work", "Find the bug", nil),
		claudeAssistant(m{"type": "thinking", "thinking": "hmm"}, m{"type": "tool_use", "name": "Bash"}),
		m{"type": "user", "message": m{"role": "user", "content": []m{{"type": "tool_result", "content": "ok"}}}},
		claudeAssistant(m{"type": "tool_use", "name": "Read"}),
		claudeAssistant(m{"type": "text", "text": "Found it."}),
		claudeUser("/work", "This session is being continued", m{"isCompactSummary": true}),
		claudeUser("/work", "Fix it", nil))
	want := []Message{{User: true, Text: "Find the bug"}, {Text: "Found it.", Steps: 2}, {User: true, Text: "Fix it"}}
	if got, err := Read(Session{Agent: "claude", Path: path}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Claude session read as %+v, %v", got, err)
	}

	path = filepath.Join(codex, "sessions", "rollout-x1.jsonl")
	writeLines(t, path, day,
		codexMetaLine("x1", "/work", nil),
		codexMessage("user", "<environment_context>cwd</environment_context>"),
		codexMessage("user", "Review the diff"),
		m{"type": "response_item", "payload": m{"type": "function_call", "name": "shell"}},
		m{"type": "response_item", "payload": m{"type": "reasoning"}},
		codexMessage("assistant", "Looks fine."))
	want = []Message{{User: true, Text: "Review the diff"}, {Text: "Looks fine.", Steps: 1}}
	if got, err := Read(Session{Agent: "codex", Path: path}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Codex session read as %+v, %v", got, err)
	}

	// The session went back after the first answer: only the current
	// branch is read.
	path = filepath.Join(pi, "--work--", "p1.jsonl")
	writeLines(t, path, day,
		piHeader("p1", "/work"),
		piEntry("a1", "", "user", "Find the bug"),
		piEntry("a2", "a1", "assistant", []m{{"type": "toolCall", "name": "bash"}, {"type": "text", "text": "Found it."}}),
		m{"type": "message", "id": "a3", "parentId": "a2", "message": m{"role": "toolResult", "content": []m{{"type": "text", "text": "ok"}}}},
		piEntry("a4", "a3", "user", "Fix it one way"),
		piEntry("a5", "a4", "assistant", "Done one way."),
		piEntry("a6", "a3", "user", "Fix it another way"),
		piEntry("a7", "a6", "assistant", []m{{"type": "thinking", "thinking": "hmm"}, {"type": "toolCall"}, {"type": "toolCall"}, {"type": "text", "text": "Done."}}))
	want = []Message{{User: true, Text: "Find the bug"}, {Text: "Found it.", Steps: 1}, {User: true, Text: "Fix it another way"}, {Text: "Done.", Steps: 2}}
	if got, err := Read(Session{Agent: "pi", Path: path}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Pi session read as %+v, %v", got, err)
	}

	path = filepath.Join(agy, "brain", "a1", ".system_generated", "logs", "transcript.jsonl")
	writeLines(t, path, day,
		agyUser("Find the bug around </USER_REQUEST>"),
		m{"source": "SYSTEM", "type": "USER_INPUT", "content": "<SYSTEM_MESSAGE>ignored</SYSTEM_MESSAGE>"},
		agyAssistant("", 2),
		agyAssistant("Checking...", 1),
		agyAssistant("Found it.", 0))
	want = []Message{{User: true, Text: "Find the bug around </USER_REQUEST>"}, {Text: "Checking...", Steps: 2}, {Text: "Found it.", Steps: 1}}
	if got, err := Read(Session{Agent: "agy", Path: path}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Agy session read as %+v, %v", got, err)
	}
}

func TestListReadsEveryClaudeHomeOnce(t *testing.T) {
	claude, _, _, _ := agentHomes(t)
	other := t.TempDir()
	project := "/work/jun"
	day := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	writeLines(t, filepath.Join(claude, "projects", claudeEncode(project), "c1.jsonl"), day, claudeUser(project, "From the default", nil))
	writeLines(t, filepath.Join(other, "projects", claudeEncode(project), "c2.jsonl"), day.Add(time.Hour), claudeUser(project, "From another", nil))
	var s Scanner
	got, err := s.List([]string{project}, map[string][]string{"claude": {other, claude, other + "/"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(got))
	for i, session := range got {
		ids[i] = session.ID
	}
	if !slices.Equal(ids, []string{"c2", "c1"}) {
		t.Fatalf("listed %v, want each home's sessions once", ids)
	}
}

func TestResumeCommandTakesOnlyPlainIDsAndTheSessionsHomeOrItsCommand(t *testing.T) {
	claude, _, _, agy := agentHomes(t)
	at := func(home string) string { return filepath.Join(home, "projects", "-work", "16f0057a-2970.jsonl") }
	if got, err := ResumeCommand(Session{Agent: "claude", ID: "16f0057a-2970", Path: at(claude)}, nil); err != nil || got != "claude --resume 16f0057a-2970" {
		t.Fatalf("Claude resumes from its default home with %q, %v", got, err)
	}
	other := filepath.Join(t.TempDir(), "Bob's config")
	want := "CLAUDE_CONFIG_DIR='" + strings.ReplaceAll(other, "'", `'\''`) + "' claude --resume 16f0057a-2970"
	if got, err := ResumeCommand(Session{Agent: "claude", ID: "16f0057a-2970", Path: at(other)}, nil); err != nil || got != want {
		t.Fatalf("Claude resumes from another home with %q, %v", got, err)
	}
	launched := map[string]string{other: "reclaude"}
	if got, err := ResumeCommand(Session{Agent: "claude", ID: "16f0057a-2970", Path: at(other)}, launched); err != nil || got != "reclaude --resume 16f0057a-2970" {
		t.Fatalf("Claude resumes from a home with a command with %q, %v", got, err)
	}
	// Known by its home, not its file, as a role keeps it.
	if got, err := ResumeCommand(Session{Agent: "claude", ID: "16f0057a-2970", Home: other}, launched); err != nil || got != "reclaude --resume 16f0057a-2970" {
		t.Fatalf("Claude resumes from a home given with %q, %v", got, err)
	}
	if got, err := ResumeCommand(Session{Agent: "claude", ID: "16f0057a-2970", Home: claude}, launched); err != nil || got != "claude --resume 16f0057a-2970" {
		t.Fatalf("Claude resumes from its default home given with %q, %v", got, err)
	}
	if got, err := ResumeCommand(Session{Agent: "codex", ID: "01a19689-cb83"}, nil); err != nil || got != "codex resume 01a19689-cb83" {
		t.Fatalf("Codex resumes with %q, %v", got, err)
	}
	file := filepath.Join(other, "--work--", "2026-11-03T02-59-02-133Z_01a19f58-8974.jsonl")
	want = "pi --session '" + strings.ReplaceAll(file, "'", `'\''`) + "'"
	if got, err := ResumeCommand(Session{Agent: "pi", ID: "01a19f58-8974", Path: file}, nil); err != nil || got != want {
		t.Fatalf("Pi resumes with %q, %v", got, err)
	}
	agyAt := func(home string) string {
		return filepath.Join(home, "brain", "16f0057a-2970", ".system_generated", "logs", "transcript.jsonl")
	}
	if got, err := ResumeCommand(Session{Agent: "agy", ID: "16f0057a-2970", Path: agyAt(agy)}, nil); err != nil || got != "agy --resume 16f0057a-2970" {
		t.Fatalf("Agy resumes from its default home with %q, %v", got, err)
	}
	if got, err := ResumeCommand(Session{Agent: "agy", ID: "16f0057a-2970", Home: agy}, nil); err != nil || got != "agy --resume 16f0057a-2970" {
		t.Fatalf("Agy resumes from its default home given with %q, %v", got, err)
	}
	wantAgy := "ANTIGRAVITY_APP_DATA_DIR='" + strings.ReplaceAll(other, "'", `'\''`) + "' agy --resume 16f0057a-2970"
	if got, err := ResumeCommand(Session{Agent: "agy", ID: "16f0057a-2970", Path: agyAt(other)}, nil); err != nil || got != wantAgy {
		t.Fatalf("Agy resumes from another home with %q, %v", got, err)
	}
	if got, err := ResumeCommand(Session{Agent: "agy", ID: "16f0057a-2970", Home: other}, nil); err != nil || got != wantAgy {
		t.Fatalf("Agy resumes from another home given with %q, %v", got, err)
	}
	for _, id := range []string{"", "x; rm -rf ~", "$(id)", "-h"} {
		if _, err := ResumeCommand(Session{Agent: "claude", ID: id}, nil); err == nil {
			t.Fatalf("ID %q was taken", id)
		}
		if _, err := ResumeCommand(Session{Agent: "agy", ID: id}, nil); err == nil {
			t.Fatalf("agy ID %q was taken", id)
		}
	}
}
