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

// skillsViewState is a Skills view's filter and tree state.
type skillsViewState struct {
	query    string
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
		l.listings = map[string]*skillListing{}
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
		ui.Row(c).FillWidth().Height(36).Shrink(0).Padding(0, 6, 0, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &st.query).Label(a.text("Filter skills", "筛选 Skills")).
				Placeholder(a.text("Filter skills", "筛选 Skills")).Height(26).FontSize(theme.Caption).Grow(1).MinWidth(60)
			if iconButton(c, refreshIcon, a.text("Refresh", "刷新"), 24, 14).Clicked() && !l.loading {
				r := a.repoFor(project.CWD)
				r.version++
				l.listings = map[string]*skillListing{}
				a.scanSkills(l, project.CWD, r.top)
			}
		})
		if l.err != nil {
			ui.Text(c, l.err.Error()).FontSize(theme.Caption).TextColor(a.theme.Danger).Padding(4, 12)
		}
		matched := matchSkills(l.skills, st.query)
		if len(matched) == 0 {
			msg := a.text("No skills found.", "没有找到 Skills。")
			if l.scanned.IsZero() {
				msg = a.text("Reading skills…", "正在读取 Skills…")
			} else if strings.TrimSpace(st.query) != "" {
				msg = a.text("No skills match.", "没有匹配的 Skills。")
			}
			ui.Text(c, msg).TextColor(a.theme.TextMuted).Padding(12)
			return
		}
		a.skillsTree(c, l, st, matched, project.Name)
	})
}

func (a *app) skillsTree(c *ui.Context, l *skillList, st *skillsViewState, list []skills.Skill, project string) {
	roots := skillRoots(list, a.text)
	st.outline.List.Header = func(i int) bool { return st.outline.Item(i).day != "" }
	children := func(n fileNode) []fileNode {
		if n.day != "" {
			return nil
		}
		if n.path == "" {
			if !st.outline.Open.Has(n) {
				return []fileNode{}
			}
			if kids := a.skillListingFor(l, n.source).children[""]; kids != nil {
				return kids
			}
			return []fileNode{}
		}
		return a.skillListingFor(l, n.source).children[n.path]
	}
	a.fileNodeOutline(c, &st.outline, roots, children, project, func(n fileNode) {
		a.skillRow(c, l, n, project)
	})
	a.followFile(&st.outline, &st.current, project)
}

func matchSkills(list []skills.Skill, query string) []skills.Skill {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return list
	}
	var out []skills.Skill
	for _, s := range list {
		text := strings.ToLower(s.Name + " " + strings.Join(s.Sources, " "))
		matched := true
		for _, w := range words {
			if !strings.Contains(text, w) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, s)
		}
	}
	return out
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
	sk, hasSkill := l.byDir[n.source]
	row := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).ContextMenu(func(m *ui.Menu) {
		a.fileMenu(m, nil, s, n, project)
	})
	if n.path == "" && hasSkill {
		row.Tooltip(strings.Join(sk.Dirs, "\n"))
	}
	row.Children(func() {
		if n.path != "" {
			ui.Text(c, path.Base(n.path)).MinWidth(0).SingleLine().Ellipsis("…")
			return
		}
		ui.Text(c, sk.Name).Bold().MinWidth(0).SingleLine().Ellipsis("…")
		ui.Text(c, strings.Join(sk.Sources, " · ")).FontSize(theme.Caption).TextColor(a.theme.TextMuted).
			MinWidth(0).Shrink(100).Grow(1).SingleLine().Ellipsis("…")
		if sl := l.listings[n.source]; sl != nil && sl.err != nil {
			ui.Text(c, a.text("unreadable", "读取失败")).FontSize(theme.Caption).TextColor(a.theme.Danger).Tooltip(sl.err.Error())
		}
	})
}
