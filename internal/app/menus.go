package app

import (
	"fmt"
	"slices"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/settings"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) applicationMenu() *mygo.Menu {
	action := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(_ *mygo.MenuItem, _ *mygo.Window) {
			if a.window != nil {
				a.window.Update(fn)
			} else {
				fn()
			}
		}
	}
	a.readingOn = a.activeReading()
	a.headingItem = &mygo.MenuItem{Label: a.text("Go to Heading…", "跳转到标题…"), Accelerator: goToHeadingKeys.accelerator(), Click: action(a.goToHeading), Disabled: !a.readingOn.heading}
	a.widthItem = &mygo.MenuItem{Label: a.text("Reading Width", "阅读宽度"), Submenu: a.widthMenu(action), Disabled: !a.readingOn.width}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Jun", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, mygo.Separator(),
			{Label: a.text("Settings…", "设置…"), Accelerator: "CmdOrCtrl+,", Click: action(a.openSettings)},
			mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Label: a.text("File", "文件"), Submenu: []*mygo.MenuItem{
			{Label: a.text("Command Palette…", "命令面板…"), Accelerator: commandPaletteKeys.accelerator(), Click: action(func() { a.openPalette("") })},
			{Label: a.text("Review Changes…", "查看改动…"), Accelerator: reviewChangesKeys.accelerator(), Click: action(a.reviewChanges)},
			{Label: a.text("Open Project…", "打开项目…"), Accelerator: openProjectKeys.accelerator(), Click: action(func() { a.openPalette("~/") })},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: a.text("View", "视图"), Submenu: slices.Concat(a.globalItems(action), []*mygo.MenuItem{
			{Label: a.text("Toggle Side Bar", "展开或收起侧边栏"), Accelerator: toggleSideKeys.accelerator(), Click: action(a.toggleSide)},
			mygo.Separator(), a.headingItem, a.widthItem, mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		})},
		{Label: a.text("Language", "语言"), Submenu: []*mygo.MenuItem{
			{Label: "English", Type: mygo.MenuItemCheckbox, Checked: !a.chinese(), Click: action(func() { a.setLanguage(false) })},
			{Label: "简体中文", Type: mygo.MenuItemCheckbox, Checked: a.chinese(), Click: action(func() { a.setLanguage(true) })},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// globalItems are the View menu's items for Global.
func (a *app) globalItems(action func(func()) func(*mygo.MenuItem, *mygo.Window)) []*mygo.MenuItem {
	items := []*mygo.MenuItem{{Label: a.text("Toggle Global", "展开或收起 Global"), Click: action(a.toggleGlobal)}}
	for _, v := range a.state.Global.Views {
		items = append(items, &mygo.MenuItem{Label: a.toggleViewLabel(v), Click: action(func() { a.toggleGlobalView(v.ID) })})
	}
	return append(items, &mygo.MenuItem{Label: a.toggleArrangeLabel(), Click: action(a.toggleGlobalArrange)})
}

func (a *app) toggleViewLabel(v *layout.View) string {
	return fmt.Sprintf(a.text("Toggle %s", "显示或隐藏：%s"), a.title(v))
}

func (a *app) toggleArrangeLabel() string {
	return a.text("Toggle Global Layout", "切换 Global 布局")
}

func (a *app) arrangeName(arrange layout.GlobalArrange) string {
	if arrange == layout.GlobalStacked {
		return a.text("Stacked", "横排")
	}
	return a.text("Side by Side", "竖排")
}

// regionMenu is the region's ⋯; items, if any, come first in it.
func (a *app) regionMenu(c *ui.Context, r *layout.Region, items func(*ui.Menu)) {
	button := iconButton(c, moreIcon, fmt.Sprintf("%s %d", a.text("Region menu", "区域菜单"), r.ID), 32, 16).
		Tooltip(a.text("Region actions", "区域操作"))
	if a.pendingFocus == r.ID && r.Active == 0 {
		button.Focus()
		a.pendingFocus = 0
	}
	button.Menu(func(m *ui.Menu) {
		if items != nil {
			items(m)
			m.Separator()
		}
		if r == a.state.Global {
			for _, v := range r.Views {
				if m.Item(a.title(v)).Checked(v.Show).Chosen() {
					a.toggleGlobalView(v.ID)
				}
			}
			m.Separator()
			for _, choice := range []layout.GlobalArrange{layout.GlobalSide, layout.GlobalStacked} {
				if m.Item(a.arrangeName(choice)).Radio(a.state.GlobalArrange == choice).Chosen() && a.state.GlobalArrange != choice {
					a.toggleGlobalArrange()
				}
			}
			m.Separator()
			if m.Item(a.text("Hide Global", "收起 Global")).Chosen() {
				a.toggleGlobal()
			}
			return
		}
		if p := a.state.CurrentPerspective(); p != nil && r == p.Side {
			for _, v := range r.Views {
				if v.Kind == layout.ViewReviews && m.Item(a.title(v)).Checked(v.Show).Chosen() {
					a.toggleSideView(v.ID)
				}
			}
			m.Separator()
			if m.Item(a.text("Hide Side Bar", "收起侧边栏")).Shortcut(toggleSideKeys.mods, toggleSideKeys.key).Chosen() {
				a.toggleSide()
			}
			return
		}
		m.Submenu(a.text("Open View", "打开视图"), func(m *ui.Menu) { a.openViewMenu(m, r.ID) })
		m.Submenu(a.text("Reopen Terminal", "重新打开终端"), func(m *ui.Menu) {
			projectName := ""
			if p := a.state.CurrentProject(); p != nil {
				projectName = p.Name
			}
			sessions := a.hiddenTerminals(projectName)
			if len(sessions) == 0 {
				m.Item(a.text("No closed terminals", "没有已关闭的终端")).Disabled(true)
			}
			for _, session := range sessions {
				label := fmt.Sprintf("%s · #%d", a.sessionTitle(session), session.ID)
				if m.Item(label).Chosen() {
					a.reopenTerminal(r.ID, session.ID)
				}
			}
		})
		if p := a.state.CurrentPerspective(); p != nil {
			if slices.Contains(p.Columns, r) {
				m.Separator()
				a.columnMenu(m, r, p)
			}
			if r == p.Bottom && m.Item(a.text("Hide Bottom Region", "收起底部区域")).Chosen() {
				a.setBottomVisible(r.ID, false)
			}
		}
	})
}

func (a *app) columnMenu(m *ui.Menu, r *layout.Region, p *layout.Perspective) {
	if m.Item(a.text("Add Column to Right", "在右侧添加列")).Disabled(len(p.Columns) >= 3).Chosen() {
		a.addColumn(r.ID)
	}
	if m.Item(a.text("Remove This Column", "移除此列")).Disabled(len(p.Columns) == 1).Chosen() {
		a.removeColumn(r.ID)
	}
}

// readingState is what the active tab has for the menu to act on:
// headings to go to, a width to read at.
type readingState struct{ heading, width bool }

func (a *app) activeReading() readingState {
	return readingState{heading: a.activeMarkdown() != nil, width: a.readsAtWidth()}
}

// syncReadingMenu enables the menu's items for pages to read as the
// active tab has what they act on.
func (a *app) syncReadingMenu() {
	on := a.activeReading()
	if a.headingItem == nil || on == a.readingOn {
		return
	}
	a.readingOn = on
	a.headingItem.SetEnabled(on.heading)
	a.widthItem.SetEnabled(on.width)
}

// widthMenu offers the widths pages read at, the current one checked.
func (a *app) widthMenu(action func(func()) func(*mygo.MenuItem, *mygo.Window)) []*mygo.MenuItem {
	items := make([]*mygo.MenuItem, len(settings.MarkdownWidths))
	for i, w := range settings.MarkdownWidths {
		items[i] = &mygo.MenuItem{Label: a.widthLabel(w), Type: mygo.MenuItemCheckbox, Checked: a.markdownWidth() == w,
			Click: action(func() { a.setMarkdownWidth(w) })}
	}
	return items
}
