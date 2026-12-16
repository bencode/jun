package remote

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bencode/jun/internal/settings"
)

// Manager owns the background SSH tunnels and herdr event streams for all
// configured remote machines.
type Manager struct {
	mu       sync.RWMutex
	sockDir  string
	onChange func(Snapshot)
	tunnels  []*tunnel
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// NewManager creates the private 0700 socket directory under runtimeDir and
// prepares one tunnel per configured remote machine.
func NewManager(runtimeDir string, remotes []settings.Remote, onChange func(Snapshot)) (*Manager, error) {
	sockDir := filepath.Join(runtimeDir, "r")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		return nil, fmt.Errorf("create remote socket directory: %w", err)
	}
	if err := os.Chmod(sockDir, 0o700); err != nil {
		return nil, fmt.Errorf("chmod remote socket directory: %w", err)
	}
	m := &Manager{
		sockDir:  sockDir,
		onChange: onChange,
	}
	for i, cfg := range remotes {
		// Short filename avoids macOS's 104-byte Unix socket sun_path limit.
		sock := filepath.Join(sockDir, fmt.Sprintf("r%d.sock", i+1))
		m.tunnels = append(m.tunnels, newTunnel(m, cfg, sock))
	}
	return m, nil
}

// Start launches background goroutines for all configured remote machines.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	tunnels := m.tunnels
	m.wg.Add(len(tunnels))
	m.mu.Unlock()

	for _, t := range tunnels {
		go func(t *tunnel) {
			defer m.wg.Done()
			t.run(runCtx)
		}(t)
	}
}

// Snapshot returns a deep copy of all remote machines and their live agents.
func (m *Manager) Snapshot() Snapshot {
	m.mu.RLock()
	tunnels := m.tunnels
	m.mu.RUnlock()

	snap := Snapshot{Machines: make([]MachineSnapshot, len(tunnels))}
	for i, t := range tunnels {
		snap.Machines[i] = t.snapshot()
	}
	return snap
}

// Client returns the immutable RPC client for machine when it is connected.
func (m *Manager) Client(machine string) (*Client, bool) {
	m.mu.RLock()
	tunnels := m.tunnels
	m.mu.RUnlock()

	for _, t := range tunnels {
		if strings.EqualFold(t.cfg.Name, machine) {
			return t.connectedClient()
		}
	}
	return nil, false
}

// Close cancels all tunnels, stops their ssh subprocesses, and waits for exit.
func (m *Manager) Close() {
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

func (m *Manager) notify() {
	if m.onChange != nil {
		m.onChange(m.Snapshot())
	}
}
