package app

import (
	"github.com/bencode/jun/internal/theme"
	"github.com/egoist/mygo/ui"
)

// confirmation asks before an action: one that cannot be undone, or, when
// safe, one the user only chooses to take, which Enter takes.
type confirmation struct {
	open                  bool
	title, detail, action string
	run                   func()
	safe                  bool
}

func (a *app) confirm(title, detail, action string, run func()) {
	a.confirmation = confirmation{open: true, title: title, detail: detail, action: action, run: run}
}

// confirmSafe asks before an action that changes nothing kept, as
// resuming a session: Enter takes it, and Esc or Cancel goes.
func (a *app) confirmSafe(title, detail, action string, run func()) {
	a.confirmation = confirmation{open: true, title: title, detail: detail, action: action, run: run, safe: true}
}

func (a *app) confirmDialog(c *ui.Context) {
	f := &a.confirmation
	cancel := func() {
		f.open = false
		if r := a.targetRegion(); r != nil {
			a.focusRegion(r.ID)
		}
	}
	modal := ui.Modal(c, &f.open, func() {
		ui.Column(c).Width(400).Gap(12).Children(func() {
			ui.Text(c, f.title).FontSize(theme.Title).Bold()
			ui.Text(c, f.detail).TextColor(a.theme.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().Children(func() {
				// Cancel takes Enter, unless the action is safe: confirming
				// ends what cannot come back.
				cancelButton := ui.Button(c, a.text("Cancel", "取消")).OnClick(cancel)
				actionButton := ui.PrimaryButton(c, f.action).OnClick(func() {
					f.open = false
					f.run()
				})
				if f.safe {
					actionButton.AutoFocus()
				} else {
					cancelButton.AutoFocus()
				}
			})
		})
	})
	if modal.Dismissed() {
		cancel()
	}
}
