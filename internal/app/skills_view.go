package app

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/repo"
	"github.com/bencode/jun/internal/skills"
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

// skillsRescan is how old a project's skill list is before showing Skills
// reads disk again.
const skillsRescan = 30 * time.Second

// skillListing is one skill directory's files, read lazily when expanded.
type skillListing struct {
	children map[string][]fileNode
	loading  bool
	err      error
}

// skillList is a project's discovered skills, keyed by project.CWD.
type skillList struct {
	skills   []skills.Skill
	byDir    map[string]skills.Skill
	listings map[string]*skillListing
	err      error
	loading  bool
	scanned  time.Time
	loads    int    // counts scans, so a later scan's result replaces an earlier one's
	repoTop  string // repository top-level used by the last scan
}

// skillsViewState is a Skills view's tree state.
type skillsViewState struct {
	outline  ui.OutlineState[fileNode]
	selected int
	current  fileNode
}

// skillsFor returns the project's skills, rescanning when stale or once the
// repository's top-level directory is known.
func (a *app) skillsFor(project *layout.Project) *skillList {
	l := a.skillLists[project.CWD]
	if l == nil {
		l = &skillList{byDir: map[string]skills.Skill{}, listings: map[string]*skillListing{}}
		a.skillLists[project.CWD] = l
	}
	r := a.repoFor(project.CWD)
	if !l.loading && !r.loading && (l.scanned.IsZero() || time.Since(l.scanned) > skillsRescan || l.repoTop != r.top) {
		a.scanSkills(l, project.CWD, r.top)
	}
	return l
}

func (a *app) scanSkills(l *skillList, dir, repoTop string) {
	l.loads++
	load := l.loads
	l.loading, l.repoTop = true, repoTop
	opts := skills.Options{
		ProjectDir:  dir,
		RepoTop:     repoTop,
		ClaudeHomes: a.claudeHomes()["claude"],
	}
	var found []skills.Skill
	var err error
	a.background(func() { found, err = skills.Scan(opts) }, func() {
		if load != l.loads {
			return
		}
		byDir := make(map[string]skills.Skill, len(found))
		for _, s := range found {
			byDir[s.Dir] = s
		}
		l.skills, l.byDir, l.err, l.loading, l.scanned = found, byDir, err, false, time.Now()
	})
}

func (a *app) skillListingFor(l *skillList, dir string) *skillListing {
	sl := l.listings[dir]
	if sl != nil {
		return sl
	}
	sl = &skillListing{loading: true}
	l.listings[dir] = sl
	load := l.loads
	var files []string
	var err error
	a.background(func() { files, err = skills.ListFiles(dir) }, func() {
		if load != l.loads || l.listings[dir] != sl {
			return
		}
		sl.children, sl.err, sl.loading = index(dir, files), err, false
	})
	return sl
}

// skillsView lists the current project's skills and global skills as a
// directory tree, reusing Files' outline and file preview/pinned tabs.
func (a *app) skillsView(c *ui.Context, v *layout.View) {
	project := a.project(v.ProjectName)
	if project == nil {
		return
	}
	l := a.skillsFor(project)
	st := a.skillViews[v.ID]
	if st == nil {
		st = &skillsViewState{selected: -1}
		st.outline.List.Selected = &st.selected
		a.skillViews[v.ID] = st
	}
	ui.Column(c.Key(v.ID)).Fill().Gap(0).Children(func() {
		ui.Row(c).FillWidth().Height(36).Padding(0, 6, 0, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if iconButton(c, refreshIcon, a.text("Refresh", "刷新"), 24, 14).Clicked() && !l.loading {
				l.listings = map[string]*skillListing{}
				a.scanSkills(l, project.CWD, a.repoFor(project.CWD).top)
			}
		})
		if l.err != nil {
			ui.Text(c, l.err.Error()).FontSize(theme.Caption).TextColor(a.theme.Danger).Padding(4, 12)
		}
		if len(l.skills) == 0 {
			msg := a.text("No skills found.", "没有找到 Skills。")
			if l.loading && l.scanned.IsZero() {
				msg = a.text("Reading skills…", "正在读取 Skills…")
			}
			ui.Text(c, msg).TextColor(a.theme.TextMuted).Padding(12)
			return
		}
		a.skillsTree(c, l, st, project.Name)
	})
}

func (a *app) skillsTree(c *ui.Context, l *skillList, st *skillsViewState, project string) {
	roots := skillRoots(l.skills, a.text)
	st.outline.List.Header = func(i int) bool { return st.outline.Item(i).day != "" }
	children := func(n fileNode) []fileNode {
		if n.day != "" {
			return nil
		}
		if n.path == "" && !st.outline.Open.Has(n) {
			return []fileNode{}
		}
		return a.skillListingFor(l, n.source).children[n.path]
	}
	a.fileNodeOutline(c, &st.outline, roots, children, project, func(n fileNode) {
		a.skillRow(c, l, n, project)
	})
	a.followFile(&st.outline, &st.current, project)
}

func skillRoots(list []skills.Skill, text func(en, zh string) string) []fileNode {
	var proj, glob []skills.Skill
	for _, s := range list {
		if s.Scope == skills.ScopeProject {
			proj = append(proj, s)
		} else {
			glob = append(glob, s)
		}
	}
	var rows []fileNode
	if len(proj) > 0 {
		rows = append(rows, fileNode{day: fmt.Sprintf(text("Project %d", "项目 %d"), len(proj))})
		for _, s := range proj {
			rows = append(rows, fileNode{source: s.Dir})
		}
	}
	if len(glob) > 0 {
		rows = append(rows, fileNode{day: fmt.Sprintf(text("Global %d", "全局 %d"), len(glob))})
		for _, s := range glob {
			rows = append(rows, fileNode{source: s.Dir})
		}
	}
	return rows
}

func (a *app) skillRow(c *ui.Context, l *skillList, n fileNode, project string) {
	if n.day != "" {
		ui.Text(c, n.day).FontSize(theme.Caption).Bold().TextColor(a.theme.TextMuted).
			FillWidth().Padding(8, 0, 4).Background(a.theme.Background)
		return
	}
	s := repo.Source{Worktree: n.source}
	row := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).ContextMenu(func(m *ui.Menu) {
		a.fileMenu(m, nil, s, n, project)
	})
	if n.path == "" {
		if sk, ok := l.byDir[n.source]; ok {
			row.Tooltip(strings.Join(sk.Dirs, "\n"))
		}
	}
	row.Children(func() {
		if n.path != "" {
			ui.Text(c, path.Base(n.path)).MinWidth(0).SingleLine().Ellipsis("…")
			return
		}
		sk := l.byDir[n.source]
		ui.Text(c, sk.Name).Bold().MinWidth(0).SingleLine().Ellipsis("…")
		ui.Text(c, strings.Join(sk.Sources, " · ")).FontSize(theme.Caption).TextColor(a.theme.TextMuted).
			MinWidth(0).Shrink(100).Grow(1).SingleLine().Ellipsis("…")
		if sl := l.listings[n.source]; sl != nil && sl.err != nil {
			ui.Text(c, a.text("unreadable", "读取失败")).FontSize(theme.Caption).TextColor(a.theme.Danger).Tooltip(sl.err.Error())
		}
	})
}
