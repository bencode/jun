package skills

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func writeSkill(t *testing.T, base, name string, extra ...string) string {
	t.Helper()
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# "+name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rel := range extra {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("content\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func clearAgentEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "PI_CODING_AGENT_DIR", "AGY_CONFIG_DIR"} {
		t.Setenv(k, "")
	}
}

func TestScanMergesSymlinksKeepsDistinctAndGroupsProjectFirst(t *testing.T) {
	clearAgentEnv(t)
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	repoTop := filepath.Join(tmp, "repo")
	project := filepath.Join(repoTop, "apps", "web")
	external := filepath.Join(tmp, "external")
	for _, d := range []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".codex", "skills"),
		filepath.Join(home, ".pi", "agent", "skills"),
		filepath.Join(home, ".gemini", "config", "skills"),
		filepath.Join(repoTop, ".agents", "skills"),
		filepath.Join(project, ".claude", "skills"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Project skills: one in project/.claude/skills, one in monorepo root/.agents/skills.
	writeSkill(t, filepath.Join(project, ".claude", "skills"), "local-only")
	writeSkill(t, filepath.Join(repoTop, ".agents", "skills"), "mono-skill")

	// Global skill in .agents/skills symlinked into .claude/skills and .pi/agent/skills -> merged.
	shared := writeSkill(t, filepath.Join(home, ".agents", "skills"), "dingtalk-doc")
	if err := os.Symlink(shared, filepath.Join(home, ".claude", "skills", "dingtalk-doc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(home, ".pi", "agent", "skills", "dingtalk-doc")); err != nil {
		t.Fatal(err)
	}

	// Same skill name pointing to two different real directories -> kept as two entries.
	kanA := writeSkill(t, filepath.Join(external, "kan-release"), "kan")
	kanB := writeSkill(t, filepath.Join(external, "kan-dev"), "kan")
	if err := os.Symlink(kanA, filepath.Join(home, ".claude", "skills", "kan")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kanA, filepath.Join(home, ".codex", "skills", "kan")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kanB, filepath.Join(home, ".pi", "agent", "skills", "kan")); err != nil {
		t.Fatal(err)
	}

	// Agent-exclusive skills + ignored entries (hidden .system, .trash, empty dir, broken symlink).
	writeSkill(t, filepath.Join(home, ".codex", "skills"), "erda-spec")
	writeSkill(t, filepath.Join(home, ".gemini", "config", "skills"), "agy-only")
	writeSkill(t, filepath.Join(home, ".codex", "skills"), ".system")
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills", "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmp, "missing"), filepath.Join(home, ".agents", "skills", "broken")); err != nil {
		t.Fatal(err)
	}

	got, err := Scan(Options{ProjectDir: project, RepoTop: repoTop, HomeDir: home})
	if err != nil {
		t.Fatalf("Scan error: %v", err)
	}

	type summary struct {
		scope   Scope
		name    string
		sources []string
	}
	var gotSummary []summary
	for _, s := range got {
		gotSummary = append(gotSummary, summary{s.Scope, s.Name, s.Sources})
	}
	want := []summary{
		{ScopeProject, "local-only", []string{".claude"}},
		{ScopeProject, "mono-skill", []string{".agents"}},
		{ScopeGlobal, "agy-only", []string{".gemini"}},
		{ScopeGlobal, "dingtalk-doc", []string{".agents", ".claude", ".pi"}},
		{ScopeGlobal, "erda-spec", []string{".codex"}},
		{ScopeGlobal, "kan", []string{".pi"}},
		{ScopeGlobal, "kan", []string{".claude", ".codex"}},
	}
	if len(gotSummary) != len(want) {
		t.Fatalf("got %d skills: %+v\nwant %d: %+v", len(gotSummary), gotSummary, len(want), want)
	}
	// Compare the two "kan" entries independent of TempDir path ordering.
	for i := 0; i < 5; i++ {
		if !reflect.DeepEqual(gotSummary[i], want[i]) {
			t.Fatalf("entry %d = %+v, want %+v", i, gotSummary[i], want[i])
		}
	}
	kanSources := [][]string{gotSummary[5].sources, gotSummary[6].sources}
	hasA := slices.ContainsFunc(kanSources, func(s []string) bool { return reflect.DeepEqual(s, []string{".claude", ".codex"}) })
	hasB := slices.ContainsFunc(kanSources, func(s []string) bool { return reflect.DeepEqual(s, []string{".pi"}) })
	if !hasA || !hasB {
		t.Fatalf("kan entries sources = %+v, want [.claude .codex] and [.pi]", kanSources)
	}
}

func TestScanReadsConfiguredClaudeHomes(t *testing.T) {
	clearAgentEnv(t)
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	claudeA := filepath.Join(tmp, "claude-a")
	claudeB := filepath.Join(tmp, "claude-b")
	shared := writeSkill(t, filepath.Join(tmp, "shared"), "team-skill")
	writeSkill(t, filepath.Join(claudeA, "skills"), "only-a")
	if err := os.MkdirAll(filepath.Join(claudeB, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(claudeA, "skills", "team-skill")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(claudeB, "skills", "team-skill")); err != nil {
		t.Fatal(err)
	}
	// Default ~/.claude is skipped when ClaudeHomes is explicitly configured.
	writeSkill(t, filepath.Join(home, ".claude", "skills"), "default-ignored")

	got, err := Scan(Options{HomeDir: home, ClaudeHomes: []string{claudeA, claudeB}})
	if err != nil {
		t.Fatalf("Scan error: %v", err)
	}
	var names []string
	for _, s := range got {
		names = append(names, s.Name)
		if s.Name == "team-skill" && !reflect.DeepEqual(s.Sources, []string{".claude"}) {
			t.Fatalf("team-skill sources = %v", s.Sources)
		}
	}
	if !reflect.DeepEqual(names, []string{"only-a", "team-skill"}) {
		t.Fatalf("names = %v, want [only-a team-skill]", names)
	}
}

func TestListFilesFollowsRootSymlinkSkipsHiddenAndDirSymlinks(t *testing.T) {
	tmp := t.TempDir()
	realDir := writeSkill(t, tmp, "my-skill", "references/guide.md", "scripts/run.sh", ".hidden/secret.txt", ".DS_Store")
	// Add a self-referencing directory symlink inside the skill to prove no infinite loop.
	if err := os.Symlink(realDir, filepath.Join(realDir, "loop")); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(tmp, "link-skill")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	files, err := ListFiles(linkDir)
	if err != nil {
		t.Fatalf("ListFiles error: %v", err)
	}
	want := []string{"SKILL.md", "references/guide.md", "scripts/run.sh"}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
}

func TestScanSkipsHomeInProjectScopeAndFollowsSymlinkedProjectAncestors(t *testing.T) {
	clearAgentEnv(t)
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	writeSkill(t, filepath.Join(home, ".agents", "skills"), "global-only")

	// Opening $HOME as a project must not list global skills twice.
	got, err := Scan(Options{ProjectDir: home, HomeDir: home})
	if err != nil {
		t.Fatalf("Scan(home) error: %v", err)
	}
	if len(got) != 1 || got[0].Scope != ScopeGlobal || got[0].Name != "global-only" {
		t.Fatalf("Scan(home) = %+v, want 1 global skill", got)
	}

	// Symlinked project path inside a repo still walks up to repoTop while
	// preserving the symlinked project path in Skill.Dir.
	realRepo := filepath.Join(tmp, "real-repo")
	realSub := filepath.Join(realRepo, "apps", "web")
	if err := os.MkdirAll(realSub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, filepath.Join(realRepo, ".agents", "skills"), "root-skill")
	writeSkill(t, filepath.Join(realSub, ".agents", "skills"), "sub-skill")
	linkRepo := filepath.Join(tmp, "link-repo")
	if err := os.Symlink(realRepo, linkRepo); err != nil {
		t.Fatal(err)
	}
	linkSub := filepath.Join(linkRepo, "apps", "web")
	got, err = Scan(Options{
		ProjectDir: linkSub,
		RepoTop:    resolveReal(realRepo),
		HomeDir:    home,
	})
	if err != nil {
		t.Fatalf("Scan(symlink project) error: %v", err)
	}
	wantSubDir := filepath.Join(linkSub, ".agents", "skills", "sub-skill")
	wantRootDir := filepath.Join(linkRepo, ".agents", "skills", "root-skill")
	if !slices.ContainsFunc(got, func(s Skill) bool { return s.Scope == ScopeProject && s.Name == "sub-skill" && s.Dir == wantSubDir }) {
		t.Fatalf("symlinked project sub-skill Dir mismatch: %+v (want %q)", got, wantSubDir)
	}
	if !slices.ContainsFunc(got, func(s Skill) bool { return s.Scope == ScopeProject && s.Name == "root-skill" && s.Dir == wantRootDir }) {
		t.Fatalf("symlinked project root-skill Dir mismatch: %+v (want %q)", got, wantRootDir)
	}

	// A leaf symlink directly to a subdirectory inside the repo still walks up
	// to repoTop via real ancestors.
	leafLink := filepath.Join(tmp, "leaf-web")
	if err := os.Symlink(realSub, leafLink); err != nil {
		t.Fatal(err)
	}
	got, err = Scan(Options{
		ProjectDir: leafLink,
		RepoTop:    resolveReal(realRepo),
		HomeDir:    home,
	})
	if err != nil {
		t.Fatalf("Scan(leaf symlink) error: %v", err)
	}
	if !slices.ContainsFunc(got, func(s Skill) bool { return s.Scope == ScopeProject && s.Name == "root-skill" }) {
		t.Fatalf("leaf symlink missed root-skill: %+v", got)
	}
}
