package app

import (
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

func (a *app) viewContent(c *ui.Context, v *layout.View) {
	if v.Kind == layout.ViewTerminal {
		a.terminalView(c, v)
		return
	}
	if v.Kind == layout.ViewAgents {
		a.agentsView(c, v)
		return
	}
	if v.Kind == layout.ViewMessages {
		a.messagesView(c)
		return
	}
	if v.Kind == layout.ViewTree {
		a.filesView(c, v)
		return
	}
	if v.Kind == layout.ViewFile {
		a.fileView(c, v)
		return
	}
	if v.Kind == layout.ViewSessions {
		a.sessionsView(c, v)
		return
	}
	if v.Kind == layout.ViewSkills {
		a.skillsView(c, v)
		return
	}
	if v.Kind == layout.ViewTranscript {
		a.transcriptView(c, v)
		return
	}
	if v.Kind == layout.ViewDiff {
		a.diffView(c, v)
		return
	}
	if v.Kind == layout.ViewReviews {
		a.reviewsView(c, v)
		return
	}
	if v.Kind == layout.ViewReview {
		a.reviewView(c, v)
		return
	}
	if v.Kind == layout.ViewTasks {
		a.tasksView(c)
		return
	}
	if v.Kind == layout.ViewSchedules {
		a.schedulesView(c)
		return
	}
	if v.Kind == layout.ViewAllTasks {
		a.allTasksView(c, v)
		return
	}
	if v.Kind == layout.ViewSettings {
		a.settingsView(c, v)
		return
	}
	a.placeholder(c, v)
}

func (a *app) placeholder(c *ui.Context, v *layout.View) {
	if a.scroll[v.ID] == nil {
		a.scroll[v.ID] = &ui.ScrollState{}
	}
	ui.Scroll(c.Key(v.ID)).Fill().TrackScroll(a.scroll[v.ID]).Children(func() {
		ui.Column(c).Padding(28).Gap(12).FillWidth().Children(func() {
			ui.Text(c, a.kindName(v.Kind)).FontSize(theme.Heading).Bold()
			if v.ProjectName != "" {
				ui.Text(c, v.ProjectName).Bold()
				for _, p := range a.state.Projects {
					if p.Name == v.ProjectName {
						ui.Text(c, p.CWD).TextColor(a.theme.TextMuted)
					}
				}
			}
			ui.Text(c, a.text("Arrives in a later iteration.", "将在后续迭代接入。")).TextColor(a.theme.TextMuted)
		})
	})
}
