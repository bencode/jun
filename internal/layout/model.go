package layout

// IDs are stable for a view's lifetime, including moves between regions.
type ViewID uint64
type RegionID uint64
type PerspectiveID uint64
type ViewKind string

const (
	ViewTerminal   ViewKind = "terminal"
	ViewTree       ViewKind = "tree" // Files, in the side region
	ViewDiff       ViewKind = "diff"
	ViewFile       ViewKind = "file"
	ViewAgents     ViewKind = "agents"     // in Global
	ViewMessages   ViewKind = "messages"   // in Global
	ViewSessions   ViewKind = "sessions"   // agents' sessions, in the side region
	ViewSkills     ViewKind = "skills"     // skills, in the side region
	ViewTranscript ViewKind = "transcript" // an agent session, read-only
	ViewSettings   ViewKind = "settings"   // the settings file, to edit
	ViewReviews    ViewKind = "reviews"    // the project's reviews, in the side region, until shown hidden
	ViewReview     ViewKind = "review"     // a review, read in a tab
	ViewTasks      ViewKind = "tasks"      // goals and their tasks, in Global
	ViewAllTasks   ViewKind = "all-tasks"  // every task, searched, in a tab
	ViewSchedules  ViewKind = "schedules"  // loops and timers, in Global, until shown hidden
)

type View struct {
	ID          ViewID      `json:"id"`
	Kind        ViewKind    `json:"kind"`
	ProjectName string      `json:"projectName"`
	File        *FileRef    `json:"file,omitempty"`       // a file view's file
	Transcript  *SessionRef `json:"transcript,omitempty"` // a transcript view's session
	Diff        *DiffRef    `json:"diff,omitempty"`       // what a Diff view compares
	Review      string      `json:"review,omitempty"`     // a review view's review, by its ID
	Show        bool        `json:"show,omitempty"`       // its fixed region shows it; tabs always show
	Share       float32     `json:"share,omitempty"`      // its weight among the views Global shows
	Width       float32     `json:"width,omitempty"`      // its dragged width in DIPs when Global is side by side
	Dir         string      `json:"dir,omitempty"`        // a terminal view's shell's directory when Jun last quit
}

// DiffRef is what a Diff view compares: a source of the view's project's
// repository, named as FileRef.Source names it, and how.
type DiffRef struct {
	Source      string `json:"source"`
	Base        string `json:"base,omitempty"` // a branch; guessed when ""
	Uncommitted bool   `json:"uncommitted,omitempty"`
	Commit      string `json:"commit,omitempty"` // one commit's changes, when set
	Unified     bool   `json:"unified,omitempty"`
}

// SessionRef is an agent session a transcript view shows.
type SessionRef struct {
	Agent string `json:"agent"` // history's name of the agent: "claude", "codex", "pi" or "agy"
	ID    string `json:"id"`
	Path  string `json:"path"` // the session's file, absolute
}

// FileRef is a file a file view shows: its path in a source of the view's
// project's repository, which Source names: a local branch, or the
// directory of a detached worktree; or its path in a directory outside the
// repository, absolute in Source.
type FileRef struct {
	Source string `json:"source"`
	Path   string `json:"path"` // relative to the repository's top level, or that directory; slash-separated
}
type Region struct {
	ID     RegionID `json:"id"`
	Views  []*View  `json:"views"`
	Active ViewID   `json:"activeView"`
}
type Perspective struct {
	ID            PerspectiveID `json:"id"`
	Name          string        `json:"name"`
	Columns       []*Region     `json:"columns"`
	Bottom        *Region       `json:"bottom"`
	BottomVisible bool          `json:"bottomVisible"`
	ColumnSplits  []float32     `json:"columnSplits"`
	TopPercent    float32       `json:"topPercent"`
	// Side is the perspective's fixed region, left of its columns.
	Side        *Region `json:"side"`
	SideVisible bool    `json:"sideVisible"`
	SideWidth   float32 `json:"sideWidth"` // in DIPs, so that the side keeps it as the room around changes
}
type Project struct {
	Name              string         `json:"name"`
	CWD               string         `json:"cwd"`
	Shelved           bool           `json:"shelved,omitempty"` // folded away in the rail; never the current project
	ActivePerspective PerspectiveID  `json:"activePerspective"`
	Perspectives      []*Perspective `json:"perspectives"`
}
type State struct {
	Projects      []*Project    `json:"projects"`
	ActiveProject string        `json:"activeProject"`
	Global        *Region       `json:"global"`
	GlobalVisible bool          `json:"globalVisible"`
	GlobalArrange GlobalArrange `json:"globalArrange,omitempty"`
	RailExpanded  bool          `json:"railExpanded"`
	TasksTab      string        `json:"tasksTab,omitempty"` // the tab Tasks shows: "" for Now, "goals"
	// Chinese, Theme and TextSize are where earlier versions kept settings
	// the settings file now holds: read once to move them there.
	Chinese       bool    `json:"chinese,omitempty"`
	Theme         string  `json:"theme,omitempty"`
	TextSize      float32 `json:"textSize,omitempty"`
	CenterPercent float32 `json:"centerPercent"`
	// MessagesHidden and AgentsPercent are where earlier versions kept what
	// Global's views now hold: read once to move them there.
	MessagesHidden bool    `json:"messagesHidden,omitempty"`
	AgentsPercent  float32 `json:"agentsPercent,omitempty"`
	nextID         uint64
}

func New() *State {
	s := &State{CenterPercent: 52}
	s.Global = s.newRegion()
	s.fill(s.Global, globalPreset, "")
	s.fillGlobalShares()
	return s
}

func (s *State) newRegion() *Region {
	s.nextID++
	return &Region{ID: RegionID(s.nextID)}
}

func (s *State) appendView(r *Region, kind ViewKind, project string) ViewID {
	s.nextID++
	v := &View{ID: ViewID(s.nextID), Kind: kind, ProjectName: project}
	r.Views = append(r.Views, v)
	r.Active = v.ID
	return v.ID
}

func (s *State) regions() []*Region {
	result := []*Region{s.Global}
	for _, p := range s.Projects {
		for _, perspective := range p.Perspectives {
			result = append(result, perspective.Columns...)
			result = append(result, perspective.Bottom, perspective.Side)
		}
	}
	return result
}

func (s *State) Region(id RegionID) *Region {
	for _, r := range s.regions() {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (s *State) CurrentProject() *Project {
	for _, p := range s.Projects {
		if p.Name == s.ActiveProject {
			return p
		}
	}
	return nil
}

func (s *State) CurrentPerspective() *Perspective {
	if p := s.CurrentProject(); p != nil {
		return p.Perspective(p.ActivePerspective)
	}
	return nil
}

func (p *Project) Perspective(id PerspectiveID) *Perspective {
	for _, perspective := range p.Perspectives {
		if perspective.ID == id {
			return perspective
		}
	}
	return nil
}
