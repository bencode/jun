// Package remote connects Jun to remote machines running herdr over SSH
// Unix-socket forwarding and mirrors their live agent state.
package remote

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/settings"
)

// ConnState describes the connection state of one remote machine's herdr tunnel.
type ConnState int

const (
	StateConnecting ConnState = iota
	StateConnected
	StateOffline
)

// Agent is one Jun-supported agent running in a pane on a remote herdr host.
type Agent struct {
	Machine    string       // configured settings.Remote.Name
	PaneID     string       // herdr pane_id, e.g. "w1:p1"
	TerminalID string       // herdr terminal_id, detects pane_id reuse across restarts
	Role       string       // synced from herdr tokens.isbell_role when verified for current session
	Name       string       // herdr pane/agent name, e.g. "agy-term-web"
	Title      string       // display title; falls back to filepath.Base(CWD)
	CWD        string       // foreground_cwd else cwd
	Kind       agent.Kind   // claude | codex | pi | agy
	Status     agent.Status // Waiting | Working | Idle
	RawStatus  string       // original herdr agent_status: blocked | working | idle | done | unknown
}

// PaneStatus is the raw pane-level state from herdr pane.get, used by stop to
// distinguish "pane gone", "same pane with agent exited", and "pane_id reused".
type PaneStatus struct {
	Exists     bool // false when herdr reports pane not found
	PaneID     string
	TerminalID string
	RawAgent   string // "" when no agent runs in the pane (back at bare shell)
}

// MachineSnapshot is a point-in-time snapshot of one configured remote machine.
type MachineSnapshot struct {
	Config    settings.Remote
	State     ConnState
	LastError string
	Agents    []Agent // sorted by PaneID ASC; empty unless State == StateConnected
}

// Snapshot is a point-in-time snapshot of all configured remote machines.
type Snapshot struct {
	Machines []MachineSnapshot // in configured order
}

// Event is one event delivered by herdr events.subscribe.
type Event struct {
	Kind        string // normalized dot form, e.g. "pane.agent_status_changed", "pane.agent_detected", "pane.updated", "pane.closed", "pane.exited"
	PaneID      string
	TerminalID  string
	Agent       string
	HasAgent    bool // true when payload explicitly carried pane or agent field
	AgentStatus string
	Title       string
	Name        string
	CWD         string
	Released    bool
}

// MapKind converts a herdr agent string into Jun's agent.Kind.
// Returns ("", false) for agents outside Jun's four supported kinds.
func MapKind(raw string) (agent.Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(agent.Claude):
		return agent.Claude, true
	case string(agent.Codex):
		return agent.Codex, true
	case string(agent.Pi):
		return agent.Pi, true
	case string(agent.Agy):
		return agent.Agy, true
	default:
		return "", false
	}
}

// MapStatus converts a herdr agent_status string into Jun's agent.Status.
func MapStatus(raw string) agent.Status {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "blocked":
		return agent.Waiting
	case "working":
		return agent.Working
	default:
		return agent.Idle
	}
}

// ValidPaneID reports whether paneID is safe to pass directly to herdr attach.
func ValidPaneID(paneID string) bool {
	if paneID == "" || len(paneID) > 64 || paneID[0] == '-' {
		return false
	}
	for i := 0; i < len(paneID); i++ {
		c := paneID[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == ':' || c == '.' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

type rpcRequest struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type rpcError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string {
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

func isNotFoundError(err *rpcError) bool {
	if err == nil {
		return false
	}
	switch err.Code {
	case "pane_not_found", "agent_not_found", "not_found":
		return true
	default:
		return false
	}
}

type rpcResponse struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

type wireAgentSession struct {
	Agent string `json:"agent"`
	Kind  string `json:"kind"` // "id" | "path"
	Value string `json:"value"`
}

type wireAgent struct {
	PaneID        string            `json:"pane_id"`
	TerminalID    string            `json:"terminal_id"`
	Name          string            `json:"name"`
	Title         string            `json:"title"`
	Agent         string            `json:"agent"`
	AgentStatus   string            `json:"agent_status"`
	CWD           string            `json:"cwd"`
	ForegroundCWD string            `json:"foreground_cwd"`
	Tokens        map[string]string `json:"tokens"`
	AgentSession  *wireAgentSession `json:"agent_session"`
}

// extractRole reads a pane's role from herdr tokens (Isbell's convention:
// isbell_role, isbell_role_session, isbell_agent, isbell_session), returning
// "" unless the role was recorded for the current agent kind and session.
func extractRole(w wireAgent, kind agent.Kind) string {
	if len(w.Tokens) == 0 {
		return ""
	}
	// Legacy Claude-only hooks omitted isbell_agent.
	tokenAgent, hasAgent := w.Tokens["isbell_agent"]
	if !hasAgent {
		tokenAgent = string(agent.Claude)
	}
	ours := tokenAgent == string(kind)
	sessionID := ""
	if ours {
		sessionID = w.Tokens["isbell_session"]
	}
	if sessionID == "" {
		sessionID = herdrSessionID(w.AgentSession, kind)
	}
	name := w.Tokens["isbell_role"]
	if !ours || sessionID == "" || w.Tokens["isbell_role_session"] != sessionID || name == "" {
		return ""
	}
	return name
}

func herdrSessionID(s *wireAgentSession, kind agent.Kind) string {
	if s == nil || s.Agent != string(kind) || s.Value == "" {
		return ""
	}
	switch s.Kind {
	case "id":
		return s.Value
	case "path":
		base := filepath.Base(s.Value)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		i := strings.LastIndexByte(stem, '_')
		if i < 0 {
			return ""
		}
		return stem[i+1:]
	default:
		return ""
	}
}

func (w wireAgent) toAgent(machine string) (Agent, bool) {
	kind, ok := MapKind(w.Agent)
	if !ok || w.PaneID == "" {
		return Agent{}, false
	}
	cwd := cmp.Or(w.ForegroundCWD, w.CWD)
	title := strings.TrimSpace(w.Title)
	if title == "" && cwd != "" {
		title = filepath.Base(cwd)
	}
	name := strings.TrimSpace(w.Name)
	return Agent{
		Machine:    machine,
		PaneID:     w.PaneID,
		TerminalID: w.TerminalID,
		Role:       extractRole(w, kind),
		Name:       name,
		Title:      title,
		CWD:        cwd,
		Kind:       kind,
		Status:     MapStatus(w.AgentStatus),
		RawStatus:  w.AgentStatus,
	}, true
}

type wireEventEnvelope struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type wireEventData struct {
	Type        string          `json:"type"`
	PaneID      string          `json:"pane_id"`
	Agent       json.RawMessage `json:"agent"`
	AgentStatus string          `json:"agent_status"`
	Title       string          `json:"title"`
	Released    bool            `json:"released"`
	Pane        *wireAgent      `json:"pane"`
}

func parseEventLine(line []byte) (Event, bool) {
	var env wireEventEnvelope
	if err := json.Unmarshal(line, &env); err != nil || env.Event == "" {
		return Event{}, false
	}
	var data wireEventData
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return Event{}, false
		}
	}
	var agentStr string
	hasAgent := len(data.Agent) > 0
	if hasAgent {
		_ = json.Unmarshal(data.Agent, &agentStr) // null stays "" with hasAgent=true
	}
	ev := Event{
		Kind:        normalizeEventKind(env.Event),
		PaneID:      data.PaneID,
		Agent:       agentStr,
		HasAgent:    hasAgent,
		AgentStatus: data.AgentStatus,
		Title:       data.Title,
		Released:    data.Released,
	}
	if data.Pane != nil {
		ev.PaneID = cmp.Or(ev.PaneID, data.Pane.PaneID)
		ev.TerminalID = data.Pane.TerminalID
		ev.Agent = cmp.Or(ev.Agent, data.Pane.Agent)
		ev.HasAgent = true
		ev.AgentStatus = cmp.Or(ev.AgentStatus, data.Pane.AgentStatus)
		ev.Title = cmp.Or(ev.Title, data.Pane.Title)
		ev.Name = data.Pane.Name
		ev.CWD = cmp.Or(data.Pane.ForegroundCWD, data.Pane.CWD)
	}
	return ev, true
}

func normalizeEventKind(raw string) string {
	switch raw {
	case "pane_agent_detected", "pane.agent_detected":
		return "pane.agent_detected"
	case "pane_agent_status_changed", "pane.agent_status_changed":
		return "pane.agent_status_changed"
	case "pane_updated", "pane.updated":
		return "pane.updated"
	case "pane_closed", "pane.closed":
		return "pane.closed"
	case "pane_exited", "pane.exited":
		return "pane.exited"
	default:
		return raw
	}
}
