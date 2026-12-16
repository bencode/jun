package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultRPCTimeout = 8 * time.Second
	maxNDJSONLine     = 4 << 20 // 4 MiB safety cap for agent.read / agent.list responses
)

// Client is an immutable, goroutine-safe handle to one machine's forwarded
// herdr.sock. It holds no shared net.Conn: every RPC dials a fresh Unix
// connection and closes it on return (herdr API is 1-request-per-connection).
// Subscribe dials its own long-lived connection.
type Client struct {
	machine  string
	sockPath string
	seq      atomic.Uint64
}

// NewClient returns a Client targeting sockPath for machine.
func NewClient(machine, sockPath string) *Client {
	return &Client{machine: machine, sockPath: sockPath}
}

func (c *Client) nextID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, c.seq.Add(1))
}

func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, *rpcError, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultRPCTimeout)
		defer cancel()
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", c.sockPath)
	if err != nil {
		return nil, nil, err
	}
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() {
		stopClose()
		_ = conn.Close()
	}()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	req := rpcRequest{ID: c.nextID("rpc"), Method: method, Params: params}
	line, err := json.Marshal(req)
	if err != nil {
		return nil, nil, err
	}
	line = append(line, '\n')
	if _, err := conn.Write(line); err != nil {
		return nil, nil, err
	}
	reader := bufio.NewReader(io.LimitReader(conn, maxNDJSONLine))
	raw, err := reader.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, err
	}
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return nil, nil, io.EOF
	}
	var resp rpcResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, fmt.Errorf("herdr %s response: %w", method, err)
	}
	if resp.Error != nil {
		return nil, resp.Error, resp.Error
	}
	return resp.Result, nil, nil
}

// ListAgents fetches all running Jun-supported agents from herdr, sorted by PaneID.
func (c *Client) ListAgents(ctx context.Context) ([]Agent, error) {
	result, _, err := c.call(ctx, "agent.list", struct{}{})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Agents []wireAgent `json:"agents"`
	}
	if err := json.Unmarshal(result, &payload); err != nil {
		return nil, fmt.Errorf("decode agent.list: %w", err)
	}
	agents := make([]Agent, 0, len(payload.Agents))
	for _, w := range payload.Agents {
		if a, ok := w.toAgent(c.machine); ok {
			agents = append(agents, a)
		}
	}
	slices.SortFunc(agents, func(x, y Agent) int { return strings.Compare(x.PaneID, y.PaneID) })
	return agents, nil
}

// GetAgent fetches one agent by paneID. Returns (zero, false, nil) when herdr
// reports the pane/agent is gone or when the agent is not one of Jun's 4 kinds.
func (c *Client) GetAgent(ctx context.Context, paneID string) (Agent, bool, error) {
	result, rpcErr, err := c.call(ctx, "agent.get", map[string]any{"target": paneID})
	if err != nil {
		if isNotFoundError(rpcErr) {
			return Agent{}, false, nil
		}
		return Agent{}, false, err
	}
	var payload struct {
		Agent *wireAgent `json:"agent"`
	}
	if err := json.Unmarshal(result, &payload); err != nil {
		return Agent{}, false, fmt.Errorf("decode agent.get: %w", err)
	}
	if payload.Agent == nil {
		return Agent{}, false, nil
	}
	a, ok := payload.Agent.toAgent(c.machine)
	return a, ok, nil
}

// GetPane fetches raw pane-level status via herdr pane.get.
func (c *Client) GetPane(ctx context.Context, paneID string) (PaneStatus, error) {
	result, rpcErr, err := c.call(ctx, "pane.get", map[string]any{"pane_id": paneID})
	if err != nil {
		if isNotFoundError(rpcErr) {
			return PaneStatus{Exists: false}, nil
		}
		return PaneStatus{}, err
	}
	var payload struct {
		Pane *wireAgent `json:"pane"`
	}
	if err := json.Unmarshal(result, &payload); err != nil {
		return PaneStatus{}, fmt.Errorf("decode pane.get: %w", err)
	}
	if payload.Pane == nil {
		return PaneStatus{Exists: false}, nil
	}
	return PaneStatus{
		Exists:     true,
		PaneID:     payload.Pane.PaneID,
		TerminalID: payload.Pane.TerminalID,
		RawAgent:   strings.TrimSpace(payload.Pane.Agent),
	}, nil
}

// Read returns screen text or ANSI from herdr agent.read.
func (c *Client) Read(ctx context.Context, paneID, source string, lines int, format string, stripANSI bool) (string, error) {
	params := map[string]any{
		"target":     paneID,
		"source":     source,
		"lines":      lines,
		"format":     format,
		"strip_ansi": stripANSI,
	}
	result, _, err := c.call(ctx, "agent.read", params)
	if err != nil {
		return "", err
	}
	var payload struct {
		Read struct {
			Text string `json:"text"`
		} `json:"read"`
	}
	if err := json.Unmarshal(result, &payload); err != nil {
		return "", fmt.Errorf("decode agent.read: %w", err)
	}
	return payload.Read.Text, nil
}

// Prompt submits text to a remote agent pane via herdr agent.prompt.
func (c *Client) Prompt(ctx context.Context, paneID, text string) error {
	_, _, err := c.call(ctx, "agent.prompt", map[string]any{
		"target": paneID,
		"text":   text,
	})
	return err
}

// ClosePane closes a remote pane via herdr pane.close, treating already-gone
// panes as success.
func (c *Client) ClosePane(ctx context.Context, paneID string) error {
	_, rpcErr, err := c.call(ctx, "pane.close", map[string]any{"pane_id": paneID})
	if isNotFoundError(rpcErr) {
		return nil
	}
	return err
}

// Subscribe opens a long-lived events.subscribe connection for global pane
// lifecycle events plus per-pane agent status changes for statusPaneIDs,
// invoking onStarted once herdr acknowledges subscription_started, then
// calling onEvent for each event until ctx is cancelled or the stream ends.
func (c *Client) Subscribe(ctx context.Context, statusPaneIDs []string, onStarted func(), onEvent func(Event)) error {
	var dialer net.Dialer
	dialCtx, dialCancel := context.WithTimeout(ctx, defaultRPCTimeout)
	conn, err := dialer.DialContext(dialCtx, "unix", c.sockPath)
	dialCancel()
	if err != nil {
		return err
	}
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() {
		stopClose()
		_ = conn.Close()
	}()

	subs := []map[string]any{
		{"type": "pane.agent_detected"},
		{"type": "pane.updated"},
		{"type": "pane.closed"},
		{"type": "pane.exited"},
	}
	for _, paneID := range statusPaneIDs {
		subs = append(subs, map[string]any{
			"type":    "pane.agent_status_changed",
			"pane_id": paneID,
		})
	}
	req := rpcRequest{
		ID:     c.nextID("sub"),
		Method: "events.subscribe",
		Params: map[string]any{"subscriptions": subs},
	}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	_ = conn.SetWriteDeadline(time.Now().Add(defaultRPCTimeout))
	if _, err := conn.Write(line); err != nil {
		return err
	}
	_ = conn.SetWriteDeadline(time.Time{})

	reader := bufio.NewReader(conn)
	// First line must be the subscription_started ack.
	_ = conn.SetReadDeadline(time.Now().Add(defaultRPCTimeout))
	ackLine, err := reader.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("subscribe ack: %w", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	var ack rpcResponse
	if err := json.Unmarshal(ackLine, &ack); err != nil {
		return fmt.Errorf("decode subscribe ack: %w", err)
	}
	if ack.Error != nil {
		return ack.Error
	}
	var ackResult struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(ack.Result, &ackResult); err != nil || ackResult.Type != "subscription_started" {
		return fmt.Errorf("unexpected subscribe ack: %s", strings.TrimSpace(string(ackLine)))
	}
	if onStarted != nil {
		onStarted()
	}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		raw, err := reader.ReadBytes('\n')
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ev, ok := parseEventLine(raw); ok && onEvent != nil {
			onEvent(ev)
		}
	}
}
