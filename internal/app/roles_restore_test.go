package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/settings"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

func TestSnapshotOpenRolesKeepsOnlyLiveAgents(t *testing.T) {
	a := testNewApp(t)
	dir := t.TempDir()
	if err := a.state.AddProject("Jun", dir); err != nil {
		t.Fatal(err)
	}
	a.rolesPath = filepath.Join(t.TempDir(), "roles.json")

	liveAgentTerm, err := a.terminals.Create("Jun", dir, func() {})
	if err != nil {
		t.Fatal(err)
	}
	shellOnlyTerm, err := a.terminals.Create("Jun", dir, func() {})
	if err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	book := roles.Book{}
	book = roles.Take(book, "Lead", roles.Session{Agent: "claude", ID: "sess-lead", Project: "Jun", Dir: dir, At: at})
	book = roles.Take(book, "ShellOnly", roles.Session{Agent: "claude", ID: "sess-shell", Project: "Jun", Dir: dir, At: at})
	book = roles.Take(book, "Stale", roles.Session{Agent: "claude", ID: "sess-stale", Project: "Jun", Dir: dir, At: at})
	book = roles.SetLead(book, "Stale", "Lead")
	book = roles.SetTimer(book, "Lead", &roles.Timer{Every: "30m", From: at, Text: "check"})
	book = roles.SetOpen(book, "Lead", false)     // live agent should become open=true
	book = roles.SetOpen(book, "ShellOnly", true) // pure shell without agent should become open=false
	book = roles.SetOpen(book, "Stale", true)     // offline stale role should become open=false
	if err := a.setRoles(book); err != nil {
		t.Fatal(err)
	}

	a.names[liveAgentTerm.ID] = "Lead"
	a.agents[liveAgentTerm.ID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	a.names[shellOnlyTerm.ID] = "ShellOnly"
	// No entry in a.agents for shellOnlyTerm.

	a.snapshotOpenRoles()

	loaded, err := roles.Load(a.rolesPath)
	if err != nil {
		t.Fatal(err)
	}
	leadRole, _ := loaded.Named("Lead")
	shellRole, _ := loaded.Named("ShellOnly")
	staleRole, _ := loaded.Named("Stale")
	if !leadRole.Open {
		t.Fatalf("live agent role was not marked open: %+v", leadRole)
	}
	if shellRole.Open {
		t.Fatalf("shell-only role stayed open: %+v", shellRole)
	}
	if staleRole.Open {
		t.Fatalf("stale offline role stayed open: %+v", staleRole)
	}
	// Other fields (Lead, Timer, Sessions) are preserved untouched.
	if staleRole.Lead != leadRole.ID {
		t.Fatalf("stale role lead changed: %+v", staleRole)
	}
	if leadRole.Timer == nil || leadRole.Timer.Every != "30m" || leadRole.Timer.Text != "check" {
		t.Fatalf("lead timer changed: %+v", leadRole.Timer)
	}
	if !reflect.DeepEqual(loaded.Sessions, book.Sessions) {
		t.Fatalf("sessions modified: got %+v, want %+v", loaded.Sessions, book.Sessions)
	}
}

func TestRoleRestoreSequentialLeadsFirstLeadAndTimer(t *testing.T) {
	oldTimeout, oldPoll, oldGap := restoreAgentTimeout, restorePollInterval, restoreRoleInterval
	restoreAgentTimeout = 5 * time.Second
	restorePollInterval = 20 * time.Millisecond
	restoreRoleInterval = 15 * time.Millisecond
	t.Cleanup(func() {
		restoreAgentTimeout, restorePollInterval, restoreRoleInterval = oldTimeout, oldPoll, oldGap
	})

	a := testNewApp(t)
	rootDir := t.TempDir()
	subDir := filepath.Join(rootDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeHome := t.TempDir()
	if err := a.state.AddProject("Parent", rootDir); err != nil {
		t.Fatal(err)
	}
	if err := a.state.AddProject("Sub", subDir); err != nil {
		t.Fatal(err)
	}
	a.prefs.Claude.ConfigDirs = []settings.ConfigDir{{Path: fakeHome, Command: "echo RESUMED"}}
	a.rolesPath = filepath.Join(t.TempDir(), "roles.json")

	// Member name "Alpha" sorts before lead "Zeta" alphabetically, so leadsFirst
	// must put "Zeta" first even though "Alpha" < "Zeta".
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	book := roles.Book{}
	book = roles.Take(book, "Alpha", roles.Session{
		Agent: "claude", ID: "sess-alpha", Home: fakeHome, Project: "", Dir: subDir, At: at,
	}) // empty Project tests longest-prefix fallback -> "Sub"
	book = roles.Take(book, "Zeta", roles.Session{
		Agent: "claude", ID: "sess-zeta", Home: fakeHome, Project: "Parent", Dir: rootDir, At: at,
	})
	book = roles.SetLead(book, "Alpha", "Zeta")
	book = roles.SetTimer(book, "Zeta", &roles.Timer{Every: "30m", From: at, Text: "lead tick"})
	book = roles.SetOpen(book, "Alpha", true)
	book = roles.SetOpen(book, "Zeta", true)
	if err := a.setRoles(book); err != nil {
		t.Fatal(err)
	}

	queue := a.rolesToRestore()
	if len(queue) != 2 || queue[0].Name != "Zeta" || queue[1].Name != "Alpha" {
		t.Fatalf("unexpected restore order: %+v", queue)
	}

	var mu sync.Mutex
	onUI := func(fn func()) bool {
		mu.Lock()
		defer mu.Unlock()
		fn()
		return true
	}

	// Verify Agents view renders the restore progress row while active, even with 0 agents.
	a.state.GlobalVisible = true
	for _, v := range a.state.Global.Views {
		if v.Kind == layout.ViewAgents {
			a.state.Global.Active = v.ID
		}
	}
	a.roleRestore = &roleRestoreState{index: 1, total: 2, current: "Zeta"}
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("Restoring roles 1/2 (Zeta)…") {
		t.Fatal("Agents view did not show restore progress row")
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	var startedOrder []string
	go func() {
		defer close(done)
		a.runRoleRestore(stop, onUI, queue)
	}()

	// Wait for the first terminal (Zeta) to be created, verify only 1 terminal
	// exists (strictly sequential), then mark it as running claude.
	var firstID terminal.ID
	eventually(t, "first role terminal created", func() bool {
		mu.Lock()
		defer mu.Unlock()
		all := a.terminals.All()
		if len(all) != 1 {
			return false
		}
		firstID = all[0].ID
		return strings.Contains(all[0].Terminal.Text(), "sess-zeta")
	})
	mu.Lock()
	startedOrder = append(startedOrder, a.roleRestore.current)
	a.agents[firstID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	mu.Unlock()

	// Wait for the second terminal (Alpha) to be created AFTER Zeta was adopted.
	var secondID terminal.ID
	eventually(t, "second role terminal created", func() bool {
		mu.Lock()
		defer mu.Unlock()
		all := a.terminals.All()
		if len(all) != 2 {
			return false
		}
		for _, s := range all {
			if s.ID != firstID {
				secondID = s.ID
			}
		}
		return secondID != 0 && strings.Contains(a.terminals.Get(secondID).Terminal.Text(), "sess-alpha")
	})
	mu.Lock()
	if a.names[firstID] != "Zeta" {
		mu.Unlock()
		t.Fatalf("Zeta was not adopted before Alpha started: names=%v", a.names)
	}
	startedOrder = append(startedOrder, a.roleRestore.current)
	a.agents[secondID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	mu.Unlock()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runRoleRestore did not finish")
	}

	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(startedOrder, []string{"Zeta", "Alpha"}) {
		t.Fatalf("startedOrder = %v, want [Zeta Alpha]", startedOrder)
	}
	if a.roleRestore != nil {
		t.Fatalf("roleRestore not cleared after completion: %+v", a.roleRestore)
	}
	tt.Frame()
	if tt.HasText("Restoring roles") {
		t.Fatal("Agents view still showed restore progress row after completion")
	}
	if a.names[firstID] != "Zeta" || a.names[secondID] != "Alpha" {
		t.Fatalf("names = %v, want Zeta & Alpha", a.names)
	}
	if a.leads[secondID] != firstID {
		t.Fatalf("Alpha lead = %d, want Zeta terminal %d", a.leads[secondID], firstID)
	}
	if timer, ok := a.timers[firstID]; !ok || timer.every != 30*time.Minute || timer.text != "lead tick" {
		t.Fatalf("Zeta timer not restored: %+v (ok=%v)", timer, ok)
	}
	if got := a.terminals.Get(secondID).ProjectName; got != "Sub" {
		t.Fatalf("Alpha project = %q, want longest-prefix Sub", got)
	}
	// Adopting Alpha should also backfill Session.Project = "Sub" in roles.json.
	alphaRole, _ := a.roles.Named("Alpha")
	alphaMem := a.roles.Memory(alphaRole.ID)
	if alphaMem[len(alphaMem)-1].Project != "Sub" {
		t.Fatalf("Alpha Session.Project = %q, want Sub", alphaMem[len(alphaMem)-1].Project)
	}
}

func TestRoleRestoreFailuresCleanShellAndPostWarnMessage(t *testing.T) {
	oldTimeout, oldPoll, oldGap := restoreAgentTimeout, restorePollInterval, restoreRoleInterval
	restoreAgentTimeout = 800 * time.Millisecond
	restorePollInterval = 25 * time.Millisecond
	restoreRoleInterval = 0
	t.Cleanup(func() {
		restoreAgentTimeout, restorePollInterval, restoreRoleInterval = oldTimeout, oldPoll, oldGap
	})

	a := testNewApp(t)
	existingDir := t.TempDir()
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	unmatchedDir := t.TempDir()
	fakeHome := t.TempDir()
	if err := a.state.AddProject("Jun", existingDir); err != nil {
		t.Fatal(err)
	}
	a.prefs.Claude.ConfigDirs = []settings.ConfigDir{{Path: fakeHome, Command: "true"}}
	a.rolesPath = filepath.Join(t.TempDir(), "roles.json")
	a.messagesPath = filepath.Join(t.TempDir(), "messages.json")

	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	book := roles.Book{}
	// 1. Pi with empty Path -> rejected before starting terminal.
	book = roles.Take(book, "PiNoPath", roles.Session{Agent: "pi", ID: "pi-1", Project: "Jun", Dir: existingDir, At: at})
	// 2. Missing explicit Project -> rejected before starting terminal.
	book = roles.Take(book, "NoProj", roles.Session{Agent: "claude", ID: "cl-1", Home: fakeHome, Project: "Deleted", Dir: existingDir, At: at})
	// 3. Empty Project with unmatched Dir -> rejected before starting terminal.
	book = roles.Take(book, "UnmatchedDir", roles.Session{Agent: "claude", ID: "cl-2", Home: fakeHome, Dir: unmatchedDir, At: at})
	// 4. Missing Dir -> rejected before starting terminal.
	book = roles.Take(book, "MissingDir", roles.Session{Agent: "claude", ID: "cl-3", Home: fakeHome, Project: "Jun", Dir: missingDir, At: at})
	// 5. Timeout (agent never starts) -> terminal started, then ended by SIGHUP.
	book = roles.Take(book, "SlowStart", roles.Session{Agent: "claude", ID: "cl-4", Home: fakeHome, Project: "Jun", Dir: existingDir, At: at})
	for _, name := range []string{"PiNoPath", "NoProj", "UnmatchedDir", "MissingDir", "SlowStart"} {
		book = roles.SetOpen(book, name, true)
	}
	if err := a.setRoles(book); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	onUI := func(fn func()) bool {
		mu.Lock()
		defer mu.Unlock()
		fn()
		return true
	}

	a.runRoleRestore(make(chan struct{}), onUI, a.rolesToRestore())

	// All 5 roles should have a warn message linked to role:<name>, and remain in a.roles.
	wantRoles := map[string]bool{
		"PiNoPath":     false,
		"NoProj":       false,
		"UnmatchedDir": false,
		"MissingDir":   false,
		"SlowStart":    false,
	}
	for _, m := range a.messages {
		if m.Kind != tool.MessageWarn {
			t.Fatalf("message %d kind = %q, want warn", m.ID, m.Kind)
		}
		if m.Link == nil || m.Link.Kind != tool.TargetRole {
			t.Fatalf("message %d link = %+v, want role link", m.ID, m.Link)
		}
		if _, ok := wantRoles[m.Link.Name]; ok {
			wantRoles[m.Link.Name] = true
		}
	}
	for name, seen := range wantRoles {
		if !seen {
			t.Errorf("no warn message posted for failed role %q (messages=%+v)", name, a.messages)
		}
		if _, ok := a.roles.Named(name); !ok {
			t.Errorf("failed role %q was deleted from roles book", name)
		}
	}

	// SlowStart's failed terminal must exit and leave no live shell behind.
	eventually(t, "failed restore terminal exited", func() bool {
		a.reapExitedTerminals(0)
		return len(a.terminals.All()) == 0
	})
}

func TestRoleRestoreAutoRestoreSettingDisabled(t *testing.T) {
	a := testNewApp(t)
	dir := t.TempDir()
	if err := a.state.AddProject("Jun", dir); err != nil {
		t.Fatal(err)
	}
	parsed, err := settings.Parse([]byte("roles:\n  autoRestore: false\n"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.RolesAutoRestore() {
		t.Fatal("RolesAutoRestore() = true for autoRestore: false")
	}
	a.prefs = parsed

	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	book := roles.Take(roles.Book{}, "Euler", roles.Session{Agent: "claude", ID: "sess-1", Project: "Jun", Dir: dir, At: at})
	book = roles.SetOpen(book, "Euler", true)
	a.roles = book

	a.startRoleRestore(make(chan struct{}))

	if a.roleRestore != nil {
		t.Fatalf("roleRestore started when autoRestore is false: %+v", a.roleRestore)
	}
	if len(a.terminals.All()) != 0 {
		t.Fatalf("terminals created when autoRestore is false: %d", len(a.terminals.All()))
	}

	// Default (unset) and explicit true both enable auto-restore.
	def, err := settings.Parse([]byte(""))
	if err != nil || !def.RolesAutoRestore() {
		t.Fatalf("default RolesAutoRestore = %v, err = %v", def.RolesAutoRestore(), err)
	}
	on, err := settings.Parse([]byte("roles:\n  autoRestore: true\n"))
	if err != nil || !on.RolesAutoRestore() {
		t.Fatalf("true RolesAutoRestore = %v, err = %v", on.RolesAutoRestore(), err)
	}
}

func TestSnapshotOpenRolesDuringRestorePreservesPendingAndDropsFailed(t *testing.T) {
	oldTimeout, oldPoll, oldGap := restoreAgentTimeout, restorePollInterval, restoreRoleInterval
	restoreAgentTimeout = 5 * time.Second
	restorePollInterval = 20 * time.Millisecond
	restoreRoleInterval = 0
	t.Cleanup(func() {
		restoreAgentTimeout, restorePollInterval, restoreRoleInterval = oldTimeout, oldPoll, oldGap
	})

	a := testNewApp(t)
	dir := t.TempDir()
	missingDir := filepath.Join(t.TempDir(), "missing")
	fakeHome := t.TempDir()
	if err := a.state.AddProject("Jun", dir); err != nil {
		t.Fatal(err)
	}
	a.prefs.Claude.ConfigDirs = []settings.ConfigDir{{Path: fakeHome, Command: "echo RESUMED"}}
	a.rolesPath = filepath.Join(t.TempDir(), "roles.json")
	a.messagesPath = filepath.Join(t.TempDir(), "messages.json")

	// Queue order (alphabetical, no leads):
	// 1. AAFailed  -> missing dir -> fails with warn, leaves pending
	// 2. BBDone    -> restored and running -> leaves pending, open via live agent
	// 3. CCActive  -> mid-restore when snapshotOpenRoles runs -> stays open via pending
	// 4. DDLater   -> not yet reached when snapshotOpenRoles runs -> stays open via pending
	// 5. EEOffline -> not open -> stays false
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	book := roles.Book{}
	book = roles.Take(book, "AAFailed", roles.Session{Agent: "claude", ID: "s-aa", Home: fakeHome, Project: "Jun", Dir: missingDir, At: at})
	book = roles.Take(book, "BBDone", roles.Session{Agent: "claude", ID: "s-bb", Home: fakeHome, Project: "Jun", Dir: dir, At: at})
	book = roles.Take(book, "CCActive", roles.Session{Agent: "claude", ID: "s-cc", Home: fakeHome, Project: "Jun", Dir: dir, At: at})
	book = roles.Take(book, "DDLater", roles.Session{Agent: "claude", ID: "s-dd", Home: fakeHome, Project: "Jun", Dir: dir, At: at})
	book = roles.Take(book, "EEOffline", roles.Session{Agent: "claude", ID: "s-ee", Home: fakeHome, Project: "Jun", Dir: dir, At: at})
	for _, name := range []string{"AAFailed", "BBDone", "CCActive", "DDLater"} {
		book = roles.SetOpen(book, name, true)
	}
	if err := a.setRoles(book); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	stop := make(chan struct{})
	onUI := func(fn func()) bool {
		select {
		case <-stop:
			return false
		default:
		}
		mu.Lock()
		defer mu.Unlock()
		select {
		case <-stop:
			return false
		default:
		}
		fn()
		return true
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runRoleRestore(stop, onUI, a.rolesToRestore())
	}()

	// Wait for BBDone's terminal (AAFailed has already failed before it) and adopt BBDone.
	var bbID terminal.ID
	eventually(t, "BBDone terminal started", func() bool {
		mu.Lock()
		defer mu.Unlock()
		if a.roleRestore == nil || a.roleRestore.current != "BBDone" {
			return false
		}
		for _, s := range a.terminals.All() {
			if strings.Contains(s.Terminal.Text(), "s-bb") {
				bbID = s.ID
				return true
			}
		}
		return false
	})
	mu.Lock()
	a.agents[bbID] = agentInfo{Kind: agent.Claude, Status: agent.Idle}
	mu.Unlock()

	// Wait until CCActive is actively restoring (mid-awaitRoleAgent), then
	// snapshot as if Jun is quitting mid-restore.
	eventually(t, "CCActive restoring", func() bool {
		mu.Lock()
		defer mu.Unlock()
		if a.roleRestore == nil || a.roleRestore.current != "CCActive" {
			return false
		}
		for _, s := range a.terminals.All() {
			if s.ID != bbID && strings.Contains(s.Terminal.Text(), "s-cc") {
				return true
			}
		}
		return false
	})

	mu.Lock()
	a.snapshotOpenRoles()
	mu.Unlock()
	close(stop)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runRoleRestore did not stop promptly")
	}

	loaded, err := roles.Load(a.rolesPath)
	if err != nil {
		t.Fatal(err)
	}
	wantOpen := map[string]bool{
		"AAFailed":  false, // failed with warn before quit
		"BBDone":    true,  // already restored & running
		"CCActive":  true,  // mid-restore (still pending)
		"DDLater":   true,  // not yet reached (still pending)
		"EEOffline": false, // offline
	}
	for name, want := range wantOpen {
		r, ok := loaded.Named(name)
		if !ok {
			t.Fatalf("role %q missing from saved roles", name)
		}
		if r.Open != want {
			t.Errorf("role %q Open = %v, want %v", name, r.Open, want)
		}
	}
}
