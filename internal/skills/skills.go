// Package skills discovers agent skill directories on disk across the shared
// .agents/skills layout and Claude Code, Codex, Pi, and Antigravity CLI.
package skills

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Scope tells whether a skill belongs to the current project or to the user.
type Scope string

const (
	ScopeProject Scope = "project"
	ScopeGlobal  Scope = "global"
)

// MaxSkillFiles bounds how many files ListFiles returns for one skill.
const MaxSkillFiles = 500

// Options configures where Scan looks for skills; empty fields fall back to
// environment variables and the user's home directory.
type Options struct {
	ProjectDir  string   // current project directory (absolute); empty scans global only
	RepoTop     string   // Git repository top-level when ProjectDir is inside one
	HomeDir     string   // user home directory; empty uses os.UserHomeDir
	ClaudeHomes []string // from settings.yaml claude.configDirs; empty uses CLAUDE_CONFIG_DIR / ~/.claude
	CodexHome   string   // empty uses CODEX_HOME / ~/.codex
	PiHome      string   // empty uses PI_CODING_AGENT_DIR / ~/.pi/agent
	AgyConfig   string   // empty uses AGY_CONFIG_DIR / ~/.gemini/config
}

// Skill is one deduplicated skill directory within its scope.
type Skill struct {
	Name    string   // directory name of the primary discovered path
	Scope   Scope    // ScopeProject or ScopeGlobal
	Dir     string   // primary discovered path (keeps symlink name; used as FileRef.Source)
	RealDir string   // filepath.EvalSymlinks(Dir), deduplication key within Scope
	Dirs    []string // every discovered path resolving to RealDir, in priority order
	Sources []string // distinct root labels where RealDir appeared (e.g. ".agents", ".claude")
}

type scanRoot struct {
	dir   string
	label string
}

var projectSubdirs = []struct {
	parts []string
	label string
}{
	{[]string{".agents", "skills"}, ".agents"},
	{[]string{".claude", "skills"}, ".claude"},
	{[]string{".codex", "skills"}, ".codex"},
	{[]string{".pi", "skills"}, ".pi"},
	{[]string{".pi", "agent", "skills"}, ".pi"},
	{[]string{".agent", "skills"}, ".agent"},
	{[]string{"_agents", "skills"}, "_agents"},
	{[]string{"_agent", "skills"}, "_agent"},
}

// Scan lists skills in the current project (first) and in the user's global
// agent directories, merging symlinks to the same real directory within each
// scope. Missing directories are ignored; other read errors are joined and
// returned alongside any skills that could be read.
func Scan(opts Options) ([]Skill, error) {
	var errs []error
	home := opts.HomeDir
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			errs = append(errs, err)
		}
	}
	if home != "" {
		home = filepath.Clean(home)
	}

	var projectSkills []Skill
	if opts.ProjectDir != "" {
		roots := projectRoots(opts.ProjectDir, opts.RepoTop, home)
		var err error
		projectSkills, err = scanScope(ScopeProject, roots)
		if err != nil {
			errs = append(errs, err)
		}
	}

	var globalSkills []Skill
	if home != "" {
		roots := globalRoots(home, opts)
		var err error
		globalSkills, err = scanScope(ScopeGlobal, roots)
		if err != nil {
			errs = append(errs, err)
		}
	}

	all := make([]Skill, 0, len(projectSkills)+len(globalSkills))
	all = append(all, projectSkills...)
	all = append(all, globalSkills...)
	return all, errors.Join(errs...)
}

func projectRoots(projectDir, repoTop, home string) []scanRoot {
	dirs := ancestors(projectDir, repoTop)
	realHome := ""
	if home != "" {
		realHome = resolveReal(home)
	}
	roots := make([]scanRoot, 0, len(dirs)*len(projectSubdirs))
	for _, d := range dirs {
		if realHome != "" && resolveReal(d) == realHome {
			continue
		}
		for _, sub := range projectSubdirs {
			parts := append([]string{d}, sub.parts...)
			roots = append(roots, scanRoot{dir: filepath.Join(parts...), label: sub.label})
		}
	}
	return roots
}

// ancestors returns projectDir up to repoTop (inclusive, nearest first) when
// projectDir is inside repoTop; otherwise just projectDir. It keeps
// projectDir's clean path when ancestors agree with the resolved hierarchy.
func ancestors(projectDir, repoTop string) []string {
	clean := filepath.Clean(projectDir)
	if repoTop == "" {
		return []string{clean}
	}
	realCur := resolveReal(clean)
	realTop := resolveReal(repoTop)
	rel, err := filepath.Rel(realTop, realCur)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return []string{clean}
	}
	var dirs []string
	cur := clean
	for {
		dirs = append(dirs, cur)
		if realCur == realTop {
			break
		}
		nextReal := filepath.Dir(realCur)
		if nextReal == realCur {
			break
		}
		nextCur := filepath.Dir(cur)
		if resolveReal(nextCur) != nextReal {
			nextCur = nextReal
		}
		cur, realCur = nextCur, nextReal
	}
	return dirs
}

func globalRoots(home string, opts Options) []scanRoot {
	roots := []scanRoot{
		{dir: filepath.Join(home, ".agents", "skills"), label: ".agents"},
	}
	for _, h := range claudeRoots(home, opts.ClaudeHomes) {
		roots = append(roots, scanRoot{dir: filepath.Join(h, "skills"), label: ".claude"})
	}
	codex := cmp.Or(opts.CodexHome, os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex"))
	roots = append(roots, scanRoot{dir: filepath.Join(filepath.Clean(codex), "skills"), label: ".codex"})

	pi := cmp.Or(opts.PiHome, os.Getenv("PI_CODING_AGENT_DIR"), filepath.Join(home, ".pi", "agent"))
	roots = append(roots, scanRoot{dir: filepath.Join(filepath.Clean(pi), "skills"), label: ".pi"})

	agy := cmp.Or(opts.AgyConfig, os.Getenv("AGY_CONFIG_DIR"), filepath.Join(home, ".gemini", "config"))
	roots = append(roots, scanRoot{dir: filepath.Join(filepath.Clean(agy), "skills"), label: ".gemini"})

	return roots
}

func claudeRoots(home string, configured []string) []string {
	var out []string
	for _, h := range configured {
		if h == "" {
			continue
		}
		c := filepath.Clean(h)
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if len(out) > 0 {
		return out
	}
	return []string{filepath.Clean(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")))}
}

func scanScope(scope Scope, roots []scanRoot) ([]Skill, error) {
	var result []Skill
	var errs []error
	byReal := map[string]int{}
	seenRoot := map[scanRoot]bool{}

	for _, r := range roots {
		r.dir = filepath.Clean(r.dir)
		if seenRoot[r] {
			continue
		}
		seenRoot[r] = true

		entries, err := os.ReadDir(r.dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			dir := filepath.Join(r.dir, name)
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				continue
			}
			mdInfo, err := os.Stat(filepath.Join(dir, "SKILL.md"))
			if err != nil || mdInfo.IsDir() {
				continue
			}
			realDir := resolveReal(dir)
			if i, ok := byReal[realDir]; ok {
				if !slices.Contains(result[i].Dirs, dir) {
					result[i].Dirs = append(result[i].Dirs, dir)
				}
				if !slices.Contains(result[i].Sources, r.label) {
					result[i].Sources = append(result[i].Sources, r.label)
				}
				continue
			}
			byReal[realDir] = len(result)
			result = append(result, Skill{
				Name:    name,
				Scope:   scope,
				Dir:     dir,
				RealDir: realDir,
				Dirs:    []string{dir},
				Sources: []string{r.label},
			})
		}
	}

	slices.SortFunc(result, func(a, b Skill) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Name, b.Name),
			strings.Compare(a.RealDir, b.RealDir),
		)
	})
	return result, errors.Join(errs...)
}

func resolveReal(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(dir)
}
