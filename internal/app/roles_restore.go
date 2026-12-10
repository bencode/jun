package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bencode/jun/internal/agent"
	"github.com/bencode/jun/internal/history"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

var (
	restoreAgentTimeout = 25 * time.Second
	restorePollInterval = 500 * time.Millisecond
	restoreRoleInterval = 3 * time.Second
)

// roleRestoreState tracks startup role restoration progress for Agents view
// and the roles still awaiting completion (including the one currently
// starting) so quitting mid-restore keeps them open for the next start.
type roleRestoreState struct {
	index   int             // 1-based position of current role (or completed count during pause)
	total   int             // total open roles queued for restore
	current string          // role currently being restored; empty during inter-role pause
	pending map[string]bool // role keys not yet finished (failed/completed roles are removed)
}

func newRoleRestoreState(queue []roles.Role) *roleRestoreState {
	pending := make(map[string]bool, len(queue))
	for _, r := range queue {
		pending[roles.Key(r.Name)] = true
	}
	st := &roleRestoreState{total: len(queue), pending: pending}
	if len(queue) > 0 {
		st.index = 1
		st.current = queue[0].Name
	}
	return st
}

func (a *app) roleRestoreStatus(st *roleRestoreState) string {
	if st.current != "" {
		return fmt.Sprintf(a.text("Restoring roles %d/%d (%s)…", "正在恢复角色 %d/%d（%s）…"), st.index, st.total, st.current)
	}
	return fmt.Sprintf(a.text("Restoring roles %d/%d…", "正在恢复角色 %d/%d…"), st.index, st.total)
}

func (a *app) invalidateWindow() {
	if a.window != nil {
		a.window.Invalidate()
	}
}

// snapshotOpenRoles updates only Role.Open in roles.json on quit: roles
// currently running an agent in a live terminal (or still pending startup
// restore) stay open=true, and all others become open=false (clearing stale
// open flags and roles whose restore already failed).
func (a *app) snapshotOpenRoles() {
	online := map[string]bool{}
	for id, name := range a.names {
		if s := a.terminals.Get(id); s == nil || s.Exited() {
			continue
		}
		if _, hasAgent := a.agents[id]; !hasAgent {
			continue
		}
		online[roles.Key(name)] = true
	}
	if a.roleRestore != nil {
		for key := range a.roleRestore.pending {
			online[key] = true
		}
	}
	book := a.roles
	for _, r := range a.roles.Roles {
		book = roles.SetOpen(book, r.Name, online[roles.Key(r.Name)])
	}
	if err := a.setRoles(book); err != nil {
		log.Printf("Jun: snapshot open roles: %v", err)
	}
}

// rolesToRestore returns open roles that are not already held by a running
// terminal, leads first (alphabetically within each tier).
func (a *app) rolesToRestore() []roles.Role {
	held := a.heldTerminals()
	var open []roles.Role
	for _, r := range a.roles.Roles {
		if r.Open && held[roles.Key(r.Name)] == 0 {
			open = append(open, r)
		}
	}
	slices.SortFunc(open, func(x, y roles.Role) int {
		return strings.Compare(roles.Key(x.Name), roles.Key(y.Name))
	})
	return leadsFirst(open)
}

// startRoleRestore resumes open roles one by one on startup (leads first,
// spaced by restoreRoleInterval) unless settings.yaml disables roles.autoRestore.
func (a *app) startRoleRestore(stop <-chan struct{}) {
	if !a.prefs.RolesAutoRestore() {
		return
	}
	queue := a.rolesToRestore()
	if len(queue) == 0 {
		return
	}
	a.roleRestore = newRoleRestoreState(queue)
	a.invalidateWindow()
	go a.runRoleRestore(stop, func(fn func()) bool { return a.onUI(stop, fn) }, queue)
}

func (a *app) runRoleRestore(stop <-chan struct{}, onUI func(func()) bool, queue []roles.Role) {
	if !onUI(func() {
		if a.roleRestore == nil || a.roleRestore.pending == nil {
			a.roleRestore = newRoleRestoreState(queue)
			a.invalidateWindow()
		}
	}) {
		return
	}
	defer onUI(func() {
		a.roleRestore = nil
		a.invalidateWindow()
	})
	for i, r := range queue {
		if !a.restoreOneRole(stop, onUI, i+1, len(queue), r.Name) {
			return
		}
		if !onUI(func() {
			if a.roleRestore != nil {
				delete(a.roleRestore.pending, roles.Key(r.Name))
				if i+1 < len(queue) && restoreRoleInterval > 0 {
					a.roleRestore.index = i + 1
					a.roleRestore.current = ""
					a.invalidateWindow()
				}
			}
		}) {
			return
		}
		if i+1 < len(queue) && restoreRoleInterval > 0 {
			select {
			case <-time.After(restoreRoleInterval):
			case <-stop:
				return
			}
		}
	}
}

type restorePlan struct {
	name    string
	sess    roles.Session
	project *layout.Project
	cmd     string
}

// restoreOneRole restores a single role sequentially. It returns false only
// when Jun is closing (stop closed / onUI returned false).
func (a *app) restoreOneRole(stop <-chan struct{}, onUI func(func()) bool, index, total int, roleName string) bool {
	var plan restorePlan
	var ready bool
	if !onUI(func() {
		if a.roleRestore != nil {
			a.roleRestore.index = index
			a.roleRestore.total = total
			a.roleRestore.current = roleName
			a.invalidateWindow()
		}
		plan, ready = a.prepareRoleRestore(roleName)
	}) {
		return false
	}
	if !ready {
		return true
	}
	if info, err := os.Stat(plan.sess.Dir); err != nil || !info.IsDir() {
		reason := fmt.Sprintf("directory %q is not a directory", plan.sess.Dir)
		if err != nil {
			reason = fmt.Sprintf("directory %q: %v", plan.sess.Dir, err)
		}
		return onUI(func() { a.failRoleRestore(plan.name, plan.project, reason) })
	}
	var termID terminal.ID
	var started bool
	if !onUI(func() { termID, started = a.startRestoreTerminal(plan) }) {
		return false
	}
	if !started {
		return true
	}
	return a.awaitRoleAgent(stop, onUI, plan, termID)
}

func (a *app) prepareRoleRestore(name string) (restorePlan, bool) {
	if a.heldTerminals()[roles.Key(name)] != 0 {
		return restorePlan{}, false
	}
	cur, ok := a.roles.Named(name)
	if !ok {
		return restorePlan{}, false
	}
	memory := a.roles.Memory(cur.ID)
	if len(memory) == 0 {
		a.failRoleRestore(cur.Name, nil, "role has no recorded session")
		return restorePlan{}, false
	}
	sess := memory[len(memory)-1]
	project := a.resolveRoleProject(sess)
	if sess.Agent == string(agent.Pi) && sess.Path == "" {
		a.failRoleRestore(cur.Name, project, "pi session has no session file path")
		return restorePlan{}, false
	}
	if project == nil {
		reason := fmt.Sprintf("project %q not found", sess.Project)
		if sess.Project == "" {
			reason = fmt.Sprintf("no project matches directory %q", sess.Dir)
		}
		a.failRoleRestore(cur.Name, nil, reason)
		return restorePlan{}, false
	}
	cmd, err := history.ResumeCommand(history.Session{
		Agent: sess.Agent, ID: sess.ID, Path: sess.Path, Home: sess.Home,
	}, a.resumeCommands())
	if err != nil {
		a.failRoleRestore(cur.Name, project, fmt.Sprintf("cannot build resume command: %v", err))
		return restorePlan{}, false
	}
	return restorePlan{name: cur.Name, sess: sess, project: project, cmd: cmd}, true
}

func (a *app) startRestoreTerminal(plan restorePlan) (terminal.ID, bool) {
	if a.heldTerminals()[roles.Key(plan.name)] != 0 {
		return 0, false
	}
	term, err := a.terminals.Create(plan.project.Name, plan.sess.Dir, a.invalidate())
	if err != nil {
		a.failRoleRestore(plan.name, plan.project, fmt.Sprintf("start terminal: %v", err))
		return 0, false
	}
	term.Terminal.Send([]byte(plan.cmd + "\r"))
	return term.ID, true
}

func (a *app) awaitRoleAgent(stop <-chan struct{}, onUI func(func()) bool, plan restorePlan, termID terminal.ID) bool {
	deadline := time.Now().Add(restoreAgentTimeout)
	for {
		var done, matched bool
		var failReason string
		if !onUI(func() {
			s := a.terminals.Get(termID)
			if s == nil || s.Exited() {
				done, failReason = true, "terminal exited before agent started"
				return
			}
			if roles.Key(a.names[termID]) == roles.Key(plan.name) {
				done, matched = true, true
				return
			}
			if info, ok := a.agents[termID]; ok && string(info.Kind) == plan.sess.Agent {
				done = true
				if err := a.adoptRoleTerminal(s, plan.name); err != nil {
					failReason = fmt.Sprintf("adopt role: %v", err)
				} else {
					matched = true
					a.invalidateWindow()
				}
			}
		}) {
			return false
		}
		if done {
			if !matched {
				return a.cleanupFailedRestore(onUI, termID, plan.name, plan.project, failReason)
			}
			return true
		}
		if !time.Now().Before(deadline) {
			reason := fmt.Sprintf("%s did not start within %s", plan.sess.Agent, restoreAgentTimeout)
			return a.cleanupFailedRestore(onUI, termID, plan.name, plan.project, reason)
		}
		select {
		case <-time.After(restorePollInterval):
		case <-stop:
			return false
		}
	}
}

func (a *app) cleanupFailedRestore(onUI func(func()) bool, termID terminal.ID, roleName string, project *layout.Project, reason string) bool {
	return onUI(func() {
		if s := a.terminals.Get(termID); s != nil {
			if s.Exited() {
				a.reapExitedTerminals(a.focusedTerminal)
			} else if err := endShell(s); err != nil {
				log.Printf("Jun: end failed restore terminal %d (%s): %v", termID, roleName, err)
				if closeErr := a.terminals.Close(termID); closeErr != nil {
					log.Printf("Jun: close failed restore terminal %d (%s): %v", termID, roleName, closeErr)
				}
			}
		}
		a.failRoleRestore(roleName, project, reason)
	})
}

func (a *app) failRoleRestore(name string, project *layout.Project, reason string) {
	if a.roleRestore != nil {
		delete(a.roleRestore.pending, roles.Key(name))
	}
	title := fmt.Sprintf(a.text("Role %s could not be restored", "角色 %s 未能自动恢复"), name)
	link := &tool.Target{Kind: tool.TargetRole, Name: name}
	if _, err := a.postSystemMessage(tool.MessageWarn, title, reason, project, link); err != nil {
		log.Printf("Jun: post role restore warning for %q: %v", name, err)
	}
}

// resolveRoleProject finds the Jun project for a role's session: explicit
// Session.Project first, else longest matching project CWD prefix for Dir.
func (a *app) resolveRoleProject(s roles.Session) *layout.Project {
	if s.Project != "" {
		return a.project(s.Project)
	}
	if s.Dir == "" {
		return nil
	}
	dir := cleanRealPath(s.Dir)
	var best *layout.Project
	bestLen := -1
	for _, p := range a.state.Projects {
		if p.CWD == "" {
			continue
		}
		root := cleanRealPath(p.CWD)
		if pathWithin(dir, root) && len(root) > bestLen {
			best, bestLen = p, len(root)
		}
	}
	return best
}

func cleanRealPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(p)
}

func pathWithin(dir, root string) bool {
	if dir == "" || root == "" {
		return false
	}
	d, r := filepath.Clean(dir), filepath.Clean(root)
	if d == r {
		return true
	}
	if r == string(filepath.Separator) {
		return strings.HasPrefix(d, r)
	}
	return strings.HasPrefix(d, r+string(filepath.Separator))
}
