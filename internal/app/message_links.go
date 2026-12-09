package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bencode/jun/internal/history"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/repo"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// messageLink is what a kind of resource means to a message.
type messageLink struct {
	// project is the resource's project, or why there is no such resource.
	project func(a *app, t tool.Target, sender *layout.Project) (*layout.Project, error)
	label   func(a *app, m message) string
	live    func(a *app, m message) bool                                      // whether it still leads somewhere
	show    func(a *app, t tool.Target, p *layout.Project, reveal bool) error // takes the user there
}

var messageLinks = map[tool.TargetKind]messageLink{
	tool.TargetTerminal: {terminalProject, terminalLabel, terminalLive, showTerminal},
	tool.TargetDiff:     {diffProject, diffLabel, terminalLive, showDiffLink},
	tool.TargetFile:     {fileLinkProject, fileLabel, projectLive, showFileLink},
	tool.TargetProject:  {namedProject, projectLabel, projectLive, showProject},
	tool.TargetRole:     {roleProject, roleLabel, roleLive, showRole},
}

// messageTerminal is the terminal the message leads to, while it runs.
func (a *app) messageTerminal(m message) (terminal.ID, bool) {
	if m.Link == nil {
		return 0, false
	}
	if m.Link.Kind == tool.TargetTerminal {
		return terminal.ID(m.Link.ID), true
	}
	if m.Link.Kind == tool.TargetRole {
		return a.roleTerminal(m.Link.Name)
	}
	return 0, false
}

// roleTerminal is the running terminal the role is in: the one of its
// name, which no other running terminal has.
func (a *app) roleTerminal(name string) (terminal.ID, bool) {
	for id, n := range a.names {
		if s := a.terminals.Get(id); s != nil && !s.Exited() && roles.Key(n) == roles.Key(name) {
			return id, true
		}
	}
	return 0, false
}

// roleProject is the project of the terminal the role is in, else the
// sender's.
func roleProject(a *app, t tool.Target, sender *layout.Project) (*layout.Project, error) {
	if _, ok := a.roles.Named(t.Name); !ok {
		return nil, errors.New("no role " + t.Name)
	}
	if id, ok := a.roleTerminal(t.Name); ok {
		return a.project(a.terminals.Get(id).ProjectName), nil
	}
	return sender, nil
}

func roleLabel(a *app, m message) string {
	label := m.Link.Name
	if id, ok := a.roleTerminal(m.Link.Name); ok {
		label += fmt.Sprintf(" #%d", id)
	}
	if m.Project != nil {
		label += " · " + m.Project.Name
	}
	return label
}

func roleLive(a *app, m message) bool {
	_, ok := a.roles.Named(m.Link.Name)
	return ok
}

// showRole goes to the terminal the role is in, or, with none, offers to
// resume its latest session in a new terminal of the message's project,
// else the current one.
func showRole(a *app, t tool.Target, p *layout.Project, reveal bool) error {
	if id, ok := a.roleTerminal(t.Name); ok {
		return showTerminal(a, tool.Target{Kind: tool.TargetTerminal, ID: uint64(id)}, p, reveal)
	}
	r, ok := a.roles.Named(t.Name)
	if !ok {
		return errors.New("no role " + t.Name)
	}
	memory := a.roles.Memory(r.ID) // a role has a session, as roles.Check tells
	s := memory[len(memory)-1]
	if !slices.Contains(a.state.Projects, p) {
		p = a.state.CurrentProject()
	}
	a.confirmSafe(fmt.Sprintf(a.text("Resume %s?", "恢复 %s？"), r.Name),
		fmt.Sprintf(a.text("%s is not running. Its latest %s session resumes in a new terminal of %s.",
			"%[1]s 没在运行。将在 %[3]s 的新终端里恢复它最近的 %[2]s 会话。"), r.Name, s.Agent, p.Name),
		a.text("Resume", "恢复"), func() {
			a.resumeSession(p.Name, history.Session{Agent: s.Agent, ID: s.ID, Path: s.Path, Home: s.Home, CWD: s.Dir})
		})
	return nil
}

func projectLive(a *app, m message) bool { return slices.Contains(a.state.Projects, m.Project) }

func terminalLive(a *app, m message) bool {
	_, err := a.toolTerminal(m.Link.ID)
	return err == nil
}

func terminalProject(a *app, t tool.Target, _ *layout.Project) (*layout.Project, error) {
	s, err := a.toolTerminal(t.ID)
	if err != nil {
		return nil, err
	}
	return a.project(s.ProjectName), nil
}

func terminalLabel(_ *app, m message) string { return fmt.Sprintf("#%d %s", m.Link.ID, m.Project.Name) }

func showTerminal(a *app, t tool.Target, _ *layout.Project, reveal bool) error {
	id := terminal.ID(t.ID)
	if _, isAgent := a.agents[id]; isAgent {
		a.clickAgent(id, reveal)
		return nil
	}
	a.revealSession(id)
	return nil
}

func diffProject(a *app, t tool.Target, _ *layout.Project) (*layout.Project, error) {
	s, err := a.toolTerminal(t.ID)
	if err != nil {
		return nil, err
	}
	if _, err := a.toolDiffSource(s); err != nil {
		return nil, err
	}
	return a.project(s.ProjectName), nil
}

func diffLabel(a *app, m message) string { return terminalLabel(a, m) + " · Diff" }

// showDiffLink goes to the tab of the Diff, wherever it is, else opens one
// in the terminal's project.
func showDiffLink(a *app, t tool.Target, _ *layout.Project, _ bool) error {
	s, err := a.toolTerminal(t.ID)
	if err != nil {
		return err
	}
	source, err := a.toolDiffSource(s)
	if err != nil {
		return err
	}
	if view := a.state.FindDiff(s.ProjectName, source.Key()); view != 0 {
		return a.revealTab(view)
	}
	if !a.enterProject(s.ProjectName) {
		return nil
	}
	return a.toolOpenDiff(s, "")
}

func fileLinkProject(a *app, t tool.Target, sender *layout.Project) (*layout.Project, error) {
	if err := a.checkFile(t.Name); err != nil {
		return nil, err
	}
	return a.fileProject(t.Name, sender), nil
}

// fileProject is the project with the deepest directory or worktree holding
// the path, else the sender's.
func (a *app) fileProject(path string, sender *layout.Project) *layout.Project {
	dir, project, depth := filepath.Dir(path), sender, 0
	for _, p := range a.state.Projects {
		sources := append(slices.Clone(a.repoFor(p.CWD).sources), repo.Source{Worktree: p.CWD})
		if s, ok := sourceAt(sources, dir); ok && len(s.Worktree) > depth {
			project, depth = p, len(s.Worktree)
		}
	}
	return project
}

func fileLabel(_ *app, m message) string { return m.Project.Name + " · " + filepath.Base(m.Link.Name) }

// showFileLink goes to the tab of the file, wherever it is, and reads it
// again, else opens one in the message's project.
func showFileLink(a *app, t tool.Target, p *layout.Project, _ bool) error {
	if err := a.checkFile(t.Name); err != nil {
		return err
	}
	project := p.Name
	n := a.fileAt(project, t.Name)
	if view := a.state.FindFile(project, layout.FileRef{Source: n.source, Path: n.path}); view != 0 {
		if st := a.fileViews[view]; st != nil {
			st.read = false
		}
		return a.revealTab(view)
	}
	if !a.enterProject(project) {
		return nil
	}
	return a.showFile(project, t.Name)
}

func namedProject(a *app, t tool.Target, _ *layout.Project) (*layout.Project, error) {
	i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return strings.EqualFold(p.Name, t.Name) })
	if i < 0 {
		return nil, errors.New("no project " + t.Name)
	}
	return a.state.Projects[i], nil
}

func projectLabel(_ *app, m message) string { return m.Project.Name }

func showProject(a *app, t tool.Target, p *layout.Project, _ bool) error {
	a.selectProject(p.Name)
	return nil
}
