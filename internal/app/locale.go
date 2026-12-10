package app

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
)

func (a *app) text(en, zh string) string {
	if a.chinese() {
		return zh
	}
	return en
}

func (a *app) kindName(kind layout.ViewKind) string {
	names := map[layout.ViewKind][2]string{
		layout.ViewTerminal: {"Terminal", "终端"}, layout.ViewTree: {"Files", "文件"},
		layout.ViewDiff: {"Diff", "差异"}, layout.ViewFile: {"File", "文件"},
		layout.ViewAgents: {"Agents", "Agents"}, layout.ViewMessages: {"Messages", "消息"}, layout.ViewSessions: {"Sessions", "会话"},
		layout.ViewSkills:     {"Skills", "Skills"},
		layout.ViewTranscript: {"Session", "会话"}, layout.ViewSettings: {"Settings", "设置"},
		layout.ViewReviews: {"Reviews", "Reviews"}, layout.ViewReview: {"Review", "Review"},
		layout.ViewTasks: {"Tasks", "任务"}, layout.ViewAllTasks: {"All Tasks", "全部任务"},
		layout.ViewSchedules: {"Schedules", "定时"},
	}
	pair := names[kind]
	return a.text(pair[0], pair[1])
}

func (a *app) title(v *layout.View) string {
	if session := a.sessionFor(v.ID); session != nil {
		return a.sessionTitle(session)
	}
	if v.File != nil {
		if v.File.Path == "SKILL.md" && filepath.IsAbs(v.File.Source) {
			return filepath.Base(v.File.Source)
		}
		return path.Base(v.File.Path)
	}
	if v.Diff != nil {
		return "Diff · " + diffSourceName(v.Diff.Source)
	}
	if v.Transcript != nil {
		if project := a.project(v.ProjectName); project != nil {
			return transcriptTitle(a, a.sessionOf(project, *v.Transcript))
		}
	}
	if v.Review != "" {
		if project := a.project(v.ProjectName); project != nil {
			if r, ok := a.reviewsFor(project).find(v.Review); ok {
				return "Review · " + diffSourceName(r.Source)
			}
		}
		return a.kindName(v.Kind)
	}
	if slices.Contains([]layout.ViewKind{layout.ViewAgents, layout.ViewTasks, layout.ViewMessages, layout.ViewSchedules, layout.ViewTree, layout.ViewSessions, layout.ViewSkills, layout.ViewReviews, layout.ViewAllTasks}, v.Kind) {
		return a.kindName(v.Kind)
	}
	return fmt.Sprintf("%s %d", a.kindName(v.Kind), v.ID)
}

func (a *app) sessionTitle(s *terminal.Session) string {
	title := shortTitle(strings.TrimSpace(s.Terminal.Title()))
	if title == "" {
		title = fmt.Sprintf("%s %d", a.text("Terminal", "终端"), s.ID)
	}
	select {
	case <-s.Terminal.Done():
		title += fmt.Sprintf(a.text(" [exited %d]", " [已退出 %d]"), s.Terminal.ExitCode())
	default:
	}
	return title
}

var shellPrompt = regexp.MustCompile(`^[^@\s]+@[^:\s]+:(.+)$`)

// shortTitle keeps only the directory of a shell's "user@host:path" title;
// titles that programs set are kept as they are.
func shortTitle(title string) string {
	if m := shellPrompt.FindStringSubmatch(title); m != nil {
		return path.Base(m[1])
	}
	return title
}
