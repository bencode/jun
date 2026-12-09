package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/settings"
	"github.com/egoist/mygo/ui"
)

func TestSkillsSideBarListsGroupsExpandsAndOpensFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "PI_CODING_AGENT_DIR", "AGY_CONFIG_DIR"} {
		t.Setenv(k, "")
	}

	projectDir := gitRepo(t)
	writeFile := func(full, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Project skill with an attached reference file.
	projSkill := filepath.Join(projectDir, ".agents", "skills", "deploy-app")
	writeFile(filepath.Join(projSkill, "SKILL.md"), "---\nname: deploy-app\n---\n# Deploy App\n")
	writeFile(filepath.Join(projSkill, "references", "checklist.md"), "# Checklist\n")

	// Global skill in .agents/skills symlinked into .claude/skills -> merged into one row.
	globSkill := filepath.Join(home, ".agents", "skills", "jun-tools")
	writeFile(filepath.Join(globSkill, "SKILL.md"), "# Jun Tools\n")
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(globSkill, filepath.Join(home, ".claude", "skills", "jun-tools")); err != nil {
		t.Fatal(err)
	}

	a := testNewApp(t)
	if err := a.state.AddProject("Jun", projectDir); err != nil {
		t.Fatal(err)
	}
	p := a.state.CurrentPerspective()
	skillsIdx := slices.IndexFunc(p.Side.Views, func(v *layout.View) bool { return v.Kind == layout.ViewSkills })
	if skillsIdx != 2 || !p.Side.Views[skillsIdx].Show {
		t.Fatalf("Skills view at index %d (views %+v)", skillsIdx, p.Side.Views)
	}
	p.SideVisible, p.Side.Active = true, p.Side.Views[skillsIdx].ID
	column := p.Columns[0]

	tt := ui.NewTester(a.view, 1200, 700)
	tt.Frame()

	l := a.skillLists[projectDir]
	if l == nil || len(l.skills) != 2 {
		t.Fatalf("scanned skills = %+v, want 2", l)
	}
	if l.skills[0].Name != "deploy-app" || l.skills[1].Name != "jun-tools" {
		t.Fatalf("unexpected skill order: %+v", l.skills)
	}

	// Expand deploy-app via Enter and open SKILL.md in a preview tab, then pin it.
	click(t, tt, "deploy-app")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	click(t, tt, "SKILL.md")
	tt.Frame()
	v := activeView(column)
	if v == nil || v.File == nil || v.File.Path != "SKILL.md" || a.previewTabs[column.ID] != v.ID {
		t.Fatalf("click SKILL.md opened %+v, preview %d", v, a.previewTabs[column.ID])
	}
	if got := a.title(v); got != "deploy-app" {
		t.Fatalf("SKILL.md tab title = %q, want %q", got, "deploy-app")
	}
	if got := fileText(a, v.ID); got != "---\nname: deploy-app\n---\n# Deploy App\n" {
		t.Fatalf("SKILL.md text = %q", got)
	}

	// Pin SKILL.md via Enter, then open an attached file in a separate preview tab.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.previewTabs[column.ID] != 0 {
		t.Fatal("Enter did not pin the preview tab")
	}

	click(t, tt, "references")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	click(t, tt, "checklist.md")
	tt.Frame()
	v2 := activeView(column)
	if v2 == nil || v2.File == nil || v2.File.Path != "references/checklist.md" || a.title(v2) != "checklist.md" {
		t.Fatalf("attached file tab = %+v, title %q", v2, a.title(v2))
	}

	// Refresh reloads open skill files when changed on disk.
	writeFile(filepath.Join(projSkill, "SKILL.md"), "# Updated Deploy\n")
	if err := a.state.SelectView(column.ID, v.ID); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, "Refresh")
	tt.Frame()
	if got := fileText(a, v.ID); got != "# Updated Deploy\n" {
		t.Fatalf("SKILL.md after Refresh = %q, want updated text", got)
	}

	// Filter narrows by skill name or source label and clears stale row selection.
	st := a.skillViews[p.Side.Views[skillsIdx].ID]
	st.selected = 1
	st.query = ".claude"
	tt.Frame()
	if st.selected != -1 {
		t.Fatalf("filter change kept selected = %d, want -1", st.selected)
	}
	if st.outline.Rows() != 2 || st.outline.Item(1).source != globSkill {
		t.Fatalf("filter '.claude' left %d rows (item 1 = %+v), want only jun-tools", st.outline.Rows(), st.outline.Item(1))
	}
	st.query = "no-such-skill"
	tt.Frame()
	if _, ok := tt.Find("No skills match."); !ok {
		t.Fatal("empty filter did not show no-match message")
	}
	st.query = ""
	tt.Frame()

	// An unreadable/empty skill listing must still treat the skill root as a
	// directory (never opening Path == "" and tripping an error modal).
	l.listings[globSkill] = &skillListing{err: os.ErrPermission}
	st.outline.Open.Add(fileNode{source: globSkill})
	tt.Frame()
	click(t, tt, "jun-tools")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.errorOpen {
		t.Fatalf("expanding unreadable skill opened error dialog: %s", a.errorMessage)
	}

	// Changing claude.configDirs invalidates cached skillLists.
	old := a.prefs
	a.prefs.Claude.ConfigDirs = []settings.ConfigDir{{Path: filepath.Join(home, "claude-alt")}}
	a.applyPrefs(&old)
	if len(a.skillLists) != 0 {
		t.Fatal("applyPrefs did not clear skillLists when claude.configDirs changed")
	}
}
