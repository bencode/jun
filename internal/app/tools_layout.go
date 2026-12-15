package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/repo"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// toolLayout changes what Jun shows for the caller, on the UI thread. The
// requests are checked first, for their errors to go to the caller rather
// than to a dialog in front of the user.
func (a *app) toolLayout(req tool.Request, callers []int) tool.Response {
	caller, err := a.toolCaller(callers, req.Caller)
	var message string
	if err == nil {
		message, err = a.toolChange(req, caller)
	}
	if err != nil {
		return tool.Response{Error: err.Error()}
	}
	return tool.Response{Message: message}
}

func (a *app) toolChange(req tool.Request, caller terminal.ID) (string, error) {
	if req.Op == tool.OpOpen && req.Target != nil && req.Target.Kind == tool.TargetFile {
		return a.toolOpenFile(req.Target.Name, caller)
	}
	if err := a.toolGuard(caller, req.Target); err != nil {
		return "", err
	}
	if req.Op == tool.OpBack || req.Op == tool.OpForward {
		move, way := layout.History.GoBack, "back"
		if req.Op == tool.OpForward {
			move, way = layout.History.GoForward, "forward"
		}
		if !a.step(move) {
			return "", fmt.Errorf("nothing to go %s to", way)
		}
		return "", nil
	}
	if req.Target == nil {
		return "", errors.New("no target")
	}
	if req.Op == tool.OpOpen {
		return "", a.toolOpen(req, caller)
	}
	return a.toolClose(*req.Target, caller)
}

// toolGuard lets a caller change what the user sees only while the user
// is with it, and Jun waits for no answer of the user's.
func (a *app) toolGuard(caller terminal.ID, target *tool.Target) error {
	if a.dialogOpen() {
		return errors.New("Jun is waiting for the user")
	}
	if caller != a.peek.id && caller != a.lastTerminal {
		return errors.New("the user is not with you")
	}
	if target != nil && target.Kind == tool.TargetTerminal && terminal.ID(target.ID) == caller {
		return errors.New("that is your own terminal")
	}
	return nil
}

func (a *app) dialogOpen() bool {
	return a.palette.open || a.projectForm.open || a.perspectiveForm.open || a.projectRename.open ||
		a.shortcutsPanel.open || a.confirmation.open || a.errorOpen ||
		a.persistence != nil && a.persistence.errorOpen
}

// toolOpenFile opens a file for the caller terminal. When the user is with
// the caller (in its on-screen terminal or peek drawer) and no dialog waits,
// it opens and focuses the file as before; otherwise it opens the file
// silently beside the caller's tab and marks it unread.
func (a *app) toolOpenFile(path string, caller terminal.ID) (string, error) {
	if err := a.checkFile(path); err != nil {
		return "", err
	}
	focused := (caller == a.peek.id || (caller == a.lastTerminal && a.terminalOnScreen(caller))) && !a.dialogOpen()
	if focused {
		project, err := a.newTerminalProject(caller)
		if err != nil {
			return "", err
		}
		if err := a.showFile(project, path); err != nil {
			return "", err
		}
		if target := a.tabsTarget(); target != nil {
			delete(a.unreadViews, target.Active)
		}
		return "", nil
	}
	project, region, after, err := a.callerRegion(caller)
	if err != nil {
		return "", err
	}
	n := a.fileAt(project, path)
	id, err := a.state.OpenFileBeside(region.ID, after, project, layout.FileRef{Source: n.source, Path: n.path})
	if err != nil {
		return "", err
	}
	if a.previewTabs[region.ID] == id {
		delete(a.previewTabs, region.ID)
	}
	if a.fileViews[id] != nil {
		a.fileViews[id].read = false
	}
	a.unreadViews[id] = true
	a.layoutChanged()
	if a.dialogOpen() {
		return fmt.Sprintf("opened beside terminal %d; a dialog is open and it is marked unread", caller), nil
	}
	return fmt.Sprintf("opened beside terminal %d; the user is elsewhere and will see it as unread", caller), nil
}

// callerRegion locates caller's terminal tab in an open (non-shelved)
// project's layout. Hidden bottom regions are accepted: the tab waits
// there unread until the user expands the bottom region.
func (a *app) callerRegion(caller terminal.ID) (string, *layout.Region, layout.ViewID, error) {
	s := a.terminals.Get(caller)
	if s == nil {
		return "", nil, 0, fmt.Errorf("no terminal %d", caller)
	}
	for vid, tid := range a.bindings {
		if tid != caller {
			continue
		}
		for _, p := range a.state.Projects {
			for _, persp := range p.Perspectives {
				for _, r := range append(slices.Clone(persp.Columns), persp.Bottom) {
					if slices.ContainsFunc(r.Views, func(v *layout.View) bool { return v.ID == vid }) {
						if p.Shelved {
							return "", nil, 0, fmt.Errorf("project %s is not open", p.Name)
						}
						project := p.Name
						if a.project(s.ProjectName) != nil {
							project = s.ProjectName
						}
						return project, r, vid, nil
					}
				}
			}
		}
	}
	if p := a.project(s.ProjectName); p == nil || p.Shelved {
		return "", nil, 0, fmt.Errorf("project %s is not open", s.ProjectName)
	}
	return "", nil, 0, fmt.Errorf("terminal %d has no open tab", caller)
}

func (a *app) toolOpen(req tool.Request, caller terminal.ID) error {
	t := *req.Target
	if t.Kind == tool.TargetProject {
		i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return strings.EqualFold(p.Name, t.Name) })
		if i < 0 {
			return fmt.Errorf("no project %s", t.Name)
		}
		a.selectProject(a.state.Projects[i].Name)
		return nil
	}
	if t.Kind == tool.TargetPerspective {
		return a.toolPerspective(t.Name)
	}
	if t.Kind != tool.TargetTerminal && t.Kind != tool.TargetDiff {
		return fmt.Errorf("cannot open %s", t.Kind)
	}
	s, err := a.toolTerminal(t.ID)
	if err != nil {
		return err
	}
	if t.Kind == tool.TargetDiff {
		return a.toolOpenDiff(s, req.In)
	}
	if !req.Peek {
		a.revealSession(s.ID)
		return nil
	}
	if _, ok := a.agents[s.ID]; !ok {
		return fmt.Errorf("terminal %d runs no agent", s.ID)
	}
	a.peekAgent(s.ID)
	return nil
}

// toolOpenDiff opens the changes of the branch the terminal is on, as its
// agent's Review Changes does, in the perspective named in, of the
// terminal's project, when given; focused, which closes any peek.
func (a *app) toolOpenDiff(s *terminal.Session, in string) error {
	source, err := a.toolDiffSource(s)
	if err != nil {
		return err
	}
	if in != "" {
		if s.ProjectName != a.state.ActiveProject {
			a.selectProject(s.ProjectName)
		}
		if err := a.toolPerspective(in); err != nil {
			return err
		}
	}
	target := a.tabsTarget()
	if target == nil {
		return errors.New("no region to open the Diff in")
	}
	a.openDiff(s.ProjectName, source.Key())
	a.focusRegion(target.ID)
	return nil
}

func (a *app) toolClose(t tool.Target, caller terminal.ID) (string, error) {
	if t.Kind == tool.TargetFile {
		return "", a.toolCloseFile(t.Name, caller)
	}
	if t.Kind == tool.TargetPeek {
		if a.peek.id == 0 {
			return "", errors.New("no peek")
		}
		a.closePeek()
		return "", nil
	}
	if t.Kind == tool.TargetPerspective {
		return a.toolClosePerspective(t.Name)
	}
	if t.Kind != tool.TargetTerminal && t.Kind != tool.TargetDiff {
		return "", fmt.Errorf("cannot close %s", t.Kind)
	}
	s, err := a.toolTerminal(t.ID)
	if err != nil {
		return "", err
	}
	return "", a.toolCloseTabs(t.Kind, s)
}

func (a *app) toolCloseFile(path string, caller terminal.ID) error {
	project, err := a.newTerminalProject(caller)
	if err != nil {
		return err
	}
	n := a.fileAt(project, path)
	refs := []layout.FileRef{{Source: n.source, Path: n.path},
		{Source: filepath.Dir(path), Path: filepath.Base(path)}} // as opened before its repository was read
	shows := func(v *layout.View) bool { return v.File != nil && slices.Contains(refs, *v.File) }
	return a.closeTabs(shows, fmt.Errorf("no tab of %s here", path))
}

// toolCloseTabs closes the terminal's tab, or the Diffs of the branch it
// is on.
func (a *app) toolCloseTabs(kind tool.TargetKind, s *terminal.Session) error {
	shows := func(v *layout.View) bool { return a.bindings[v.ID] == s.ID }
	missing := fmt.Errorf("terminal %d has no tab here", s.ID)
	if kind == tool.TargetDiff {
		source, err := a.toolDiffSource(s)
		if err != nil {
			return err
		}
		shows = func(v *layout.View) bool {
			return v.Kind == layout.ViewDiff && v.ProjectName == s.ProjectName && v.Diff != nil && v.Diff.Source == source.Key()
		}
		missing = fmt.Errorf("no Diff of %s here", diffSourceName(source.Key()))
	}
	return a.closeTabs(shows, missing)
}

// closeTabs closes the tabs that shows picks in the current perspective's
// columns and bottom, or returns missing when there are none.
func (a *app) closeTabs(shows func(*layout.View) bool, missing error) error {
	p := a.state.CurrentPerspective()
	if p == nil {
		return errors.New("no perspective")
	}
	closed := false
	for _, r := range append(slices.Clone(p.Columns), p.Bottom) {
		for _, v := range slices.Clone(r.Views) {
			if shows(v) {
				a.closeViewKeepSession(r.ID, v.ID)
				closed = true
			}
		}
	}
	if !closed {
		return missing
	}
	return nil
}

// toolClosePerspective deletes a perspective of the current project as
// Delete Perspective… does: the user confirms closing terminals in it.
func (a *app) toolClosePerspective(name string) (string, error) {
	project := a.state.CurrentProject()
	if project == nil {
		return "", errors.New("no project")
	}
	i := slices.IndexFunc(project.Perspectives, func(p *layout.Perspective) bool { return strings.EqualFold(p.Name, name) })
	if i < 0 {
		return "", fmt.Errorf("no perspective %s in %s", name, project.Name)
	}
	if len(project.Perspectives) == 1 {
		return "", errors.New("a project keeps at least one perspective")
	}
	a.confirmDeletePerspective(project.Perspectives[i])
	if a.confirmation.open {
		return "waiting for the user to confirm", nil
	}
	return "", nil
}

func (a *app) toolTerminal(id uint64) (*terminal.Session, error) {
	s := a.terminals.Get(terminal.ID(id))
	if s == nil || s.Exited() {
		return nil, fmt.Errorf("no terminal %d", id)
	}
	return s, nil
}

// resolveTerminal finds a running terminal by id, or by name (case-insensitive)
// when name is non-empty. A known role not running in any terminal is reported
// distinctly from an unknown name.
func (a *app) resolveTerminal(id uint64, name *string) (*terminal.Session, error) {
	if name == nil || *name == "" {
		return a.toolTerminal(id)
	}
	if err := tool.CheckName(*name); err != nil {
		return nil, err
	}
	if tid := a.heldTerminals()[roles.Key(*name)]; tid != 0 {
		return a.terminals.Get(tid), nil
	}
	if r, ok := a.roles.Named(*name); ok {
		return nil, fmt.Errorf("%s is not running in any terminal", r.Name)
	}
	return nil, fmt.Errorf("no running terminal named %q", *name)
}

var (
	// errRepoLoading tells that the branches of a terminal's repository
	// are still being read.
	errRepoLoading = errors.New("the repository is still loading")
	// errNoWorktree tells that the terminal is in none of the worktrees
	// read, which an agent may have made since.
	errNoWorktree = errors.New("in no worktree")
)

// toolDiffSource is the branch, or detached worktree, the terminal's shell
// is in.
func (a *app) toolDiffSource(s *terminal.Session) (repo.Source, error) {
	project := a.project(s.ProjectName)
	if project == nil {
		return repo.Source{}, fmt.Errorf("no project %s", s.ProjectName)
	}
	r := a.repoFor(project.CWD)
	if r.loading {
		return repo.Source{}, errRepoLoading
	}
	if r.err != nil {
		return repo.Source{}, r.err
	}
	dir := agentDir(s)
	source, ok := sourceAt(r.sources, dir)
	if !ok {
		return repo.Source{}, fmt.Errorf("%s is %w of %s", dir, errNoWorktree, project.Name)
	}
	return source, nil
}

// toolPerspective selects the current project's perspective of the name,
// whatever its case, making it as New Perspective… does when there is
// none.
func (a *app) toolPerspective(name string) error {
	project := a.state.CurrentProject()
	if project == nil {
		return errors.New("no project")
	}
	if i := slices.IndexFunc(project.Perspectives, func(p *layout.Perspective) bool { return strings.EqualFold(p.Name, name) }); i >= 0 {
		a.selectPerspective(project.Perspectives[i].ID)
		return nil
	}
	if _, err := a.state.AddPerspective(name); err != nil {
		return err
	}
	a.layoutChanged()
	a.focusCurrentPerspective()
	return nil
}
