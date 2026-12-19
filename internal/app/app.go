package app

import (
	"fmt"
	"log"
	"os"

	"github.com/bencode/jun/internal/config"
	"github.com/bencode/jun/internal/goals"
	"github.com/bencode/jun/internal/history"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/remote"
	"github.com/bencode/jun/internal/roles"
	"github.com/bencode/jun/internal/settings"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/theme"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo"
	ghostty "github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type app struct {
	state       *layout.State
	persistence *persistence
	window      *mygo.Window
	theme       *ui.Theme
	// headingItem and widthItem are the menu's Go to Heading and Reading
	// Width, nil until the menu is built, enabled as readingOn says.
	headingItem, widthItem *mygo.MenuItem
	readingOn              readingState
	projectForm            struct {
		open              bool
		name, path, error string
	}
	palette struct {
		open      bool
		query     string
		highlight int
		// caretEnd puts the caret after a query the palette completed, once
		// its input shows it.
		caretEnd  bool
		themes    []string // the themes listed, in theme mode; nil otherwise
		previewed string   // the theme shown while choosing
		reveal    bool     // scrolls the highlight into view once, on opening
	}
	shortcutsPanel struct {
		open  bool
		query string
	}
	prefs           settings.Settings // the settings file's, as last read without error
	prefsErr        error             // why the settings file last failed to read
	settingsPath    string            // the settings file
	settingsTab     *settingsTab      // the settings tab's editor, while it is open
	messages        []message         // the least recently active first
	lastMessage     uint64            // the last message's ID
	messagesPath    string            // the file messages are kept in; none: they are not
	messagesList    ui.ListState
	messageSelected uint64  // ID of the message chosen, even if its row moves
	messagesWidth   float32 // the list's, for the rows to tell which texts fold
	selectedTask    int     // the task chosen in Tasks, whose messages and agent stand out; 0 none
	tasksList       ui.ListState
	taskRowSel      int       // the row chosen in Tasks
	taskFolds       taskFolds // which folds of Tasks are open
	allTasks        map[layout.ViewID]*allTasksState
	perspectiveForm struct {
		open        bool
		project     string
		id          layout.PerspectiveID
		name, error string
		selectName  bool // selects the name once, on opening
	}
	projectRename struct {
		open                 bool
		project, name, error string
	}
	confirmation    confirmation
	quitConfirmed   bool // the user agreed to end the terminals' programs
	terminals       *terminal.Store
	bindings        map[layout.ViewID]terminal.ID
	terminalErrors  map[layout.ViewID]error
	activeRegion    layout.RegionID
	lastTabs        layout.RegionID // the column or bottom region last focused
	pendingFocus    layout.RegionID
	focusedTerminal layout.ViewID
	scroll          map[layout.ViewID]*ui.ScrollState
	errorMessage    string
	errorOpen       bool
	agents          map[terminal.ID]agentInfo
	runtimeDir       string                      // per-run scratch dir for terminal PIDs and loop status files
	loopSeq          uint64                      // monotonic sequence for loop status file names
	loops            map[terminal.ID]loop        // by the terminal each runs in
	loopStates       map[terminal.ID]loopState   // latest parsed loop status, read during the 1s poll
	loopsPath        string                      // the file loops are kept in; none: they are not
	keptLoops        []storedLoop                // saved loops whose project was missing on restore
	schedulesList    ui.ListState
	scheduleSelected scheduleKey                 // stable key of the row chosen in Schedules
	leads           map[terminal.ID]terminal.ID // each terminal's lead, by the terminal led
	names           map[terminal.ID]string      // what agents call terminals, given with terminals update
	roles           roles.Book                  // names that last, with their sessions
	rolesPath       string                      // the file roles are kept in; none: they are not
	roleRestore     *roleRestoreState           // progress while startup role restore is running; nil when idle
	goals           goals.Book                  // what the user means to get done, kept across runs
	goalsPath       string                      // the file goals are kept in; none: they are not
	timers          map[terminal.ID]agentTimer  // when to signal the agents in terminals, set with terminals update
	ttys            map[terminal.ID]string
	agentPolling    bool
	heldSends       map[terminal.ID][]string // texts sent to agents while the user had a draft, in order
	stopping        map[terminal.ID]bool     // terminals currently undergoing jun tool stop
	remoteMgr       *remote.Manager
	remoteSnap      remote.Snapshot             // UI-thread-only mirror of remote machines & agents
	remoteAttach    map[remoteKey]attachBinding // active local ssh attach terminal per remote pane
	attachRemote    map[terminal.ID]remoteKey   // reverse lookup for Peek and terminal exit cleanup
	remoteStopping  map[remoteKey]bool          // remote panes currently undergoing jun tool stop
	watched         watchedAgents               // what `jun tool watch` has told
	watchers        map[chan tool.Event]bool // the watches running, by their queues
	agentViews      map[layout.ViewID]*agentsViewState
	stars           agentStars                        // in-memory starred agents for this run
	lastTerminal    terminal.ID                       // the session of the terminal last focused
	peek            agentPeek                         // the agent in the drawer beside Global
	route           routeState                        // where the user was, to go back and forward
	tools           *tool.Server                      // agent tools' socket; nil when unavailable
	viewSizes       map[terminal.ID]ui.Rect           // each terminal's view as last laid out in its tab
	repos           map[string]*repoState             // Files' repositories, by project directory
	trees           map[layout.ViewID]*filesViewState // Files views' trees
	fileViews       map[layout.ViewID]*fileViewState  // what file views read
	previewTabs     map[layout.RegionID]layout.ViewID // each region's preview tab, which the next file opened replaces
	focusFileSearch bool                              // ⌘P asked to focus Files' search field
	history         history.Scanner                   // agents' sessions, read once each as they change
	sessionLists    map[string]*sessionList           // projects' agent sessions, by project directory
	sessionViews    map[layout.ViewID]*sessionsViewState
	skillLists      map[string]*skillList // projects' skills, by project directory
	skillViews      map[layout.ViewID]*skillsViewState
	transcripts     map[layout.ViewID]*transcriptState
	diffs           map[layout.ViewID]*diffViewState
	reviewRoot      string                 // where reviews live
	reviewLists     map[string]*reviewList // projects' reviews, by project directory
	reviewViews     map[layout.ViewID]*reviewsViewState
	reviewsChanged  int                          // counts changes of reviews, for views to place their marks again
	reviewNotices   map[string]string            // how a jump to a note went, by noteKey
	jumps           map[layout.ViewID]noteJump   // notes views are to go to
	drafts          map[layout.ViewID]*noteDraft // the notes being written
}

func newApp(runtimeDir string) *app {
	a := &app{state: layout.New(), theme: theme.UI(theme.Default, nil), scroll: map[layout.ViewID]*ui.ScrollState{},
		runtimeDir: runtimeDir,
		terminals:  terminal.NewStore(runtimeDir), bindings: map[layout.ViewID]terminal.ID{}, terminalErrors: map[layout.ViewID]error{},
		agents: map[terminal.ID]agentInfo{}, heldSends: map[terminal.ID][]string{}, stopping: map[terminal.ID]bool{},
		remoteAttach: map[remoteKey]attachBinding{}, attachRemote: map[terminal.ID]remoteKey{}, remoteStopping: map[remoteKey]bool{},
		watchers: map[chan tool.Event]bool{}, loops: map[terminal.ID]loop{}, loopStates: map[terminal.ID]loopState{}, leads: map[terminal.ID]terminal.ID{}, names: map[terminal.ID]string{}, timers: map[terminal.ID]agentTimer{}, ttys: map[terminal.ID]string{}, viewSizes: map[terminal.ID]ui.Rect{},
		agentViews: map[layout.ViewID]*agentsViewState{}, repos: map[string]*repoState{}, trees: map[layout.ViewID]*filesViewState{},
		fileViews: map[layout.ViewID]*fileViewState{}, previewTabs: map[layout.RegionID]layout.ViewID{},
		sessionLists: map[string]*sessionList{}, sessionViews: map[layout.ViewID]*sessionsViewState{},
		skillLists: map[string]*skillList{}, skillViews: map[layout.ViewID]*skillsViewState{},
		transcripts: map[layout.ViewID]*transcriptState{},
		diffs:       map[layout.ViewID]*diffViewState{}, reviewLists: map[string]*reviewList{}, reviewViews: map[layout.ViewID]*reviewsViewState{},
		reviewNotices: map[string]string{}, jumps: map[layout.ViewID]noteJump{}, drafts: map[layout.ViewID]*noteDraft{}}
	a.terminals.OnEscape(a.peekEscaped)
	return a
}

func Run() error {
	mygo.App.SetName("Jun")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	if err := ghostty.Load(); err != nil {
		return fmt.Errorf("load terminal library: %w", err)
	}
	runtimeDir, err := os.MkdirTemp("", "jun-terminals-")
	if err != nil {
		return fmt.Errorf("create runtime directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(runtimeDir); err != nil {
			log.Printf("remove runtime directory: %v", err)
		}
	}()
	a := newApp(runtimeDir)
	defer a.closeTerminals()
	path, err := config.DefaultPath()
	if err != nil {
		a.persistence = &persistence{}
		a.report(fmt.Errorf("%s: %w", a.text("Configuration path unavailable; saving is disabled for this session", "配置路径不可用；本次运行已停用保存"), err))
	} else {
		a.restoreConfig(path)
		a.restoreRoles(path)
		a.restoreGoals(path)
		a.restoreMessages(path)
	}
	removeOldMessages(path)
	a.startPrefs()
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		if a.window == nil {
			return
		}
		if a.window.IsMinimized() {
			a.window.Restore()
		}
		a.window.Show()
		a.window.Focus()
		mygo.App.Focus()
		a.window.Update(func() { a.openArgs(args, wd) })
	})
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(a.applicationMenu())
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title: "Jun", Width: 1440, Height: 900, MinWidth: 1000, MinHeight: 640,
			Content: ui.View(a.view),
		})
		a.matchAppearance()
		stopAgents := make(chan struct{})
		a.window.OnClose(a.beforeClose)
		a.window.OnClosed(func() {
			close(stopAgents)
			a.stopTools()
			a.stopRemotes()
			a.closeTerminals()
		})
		a.window.OnBlur(a.saveInBackground)
		a.window.OnHide(a.saveInBackground)
		a.watchPrefs()
		a.startTools(path, stopAgents)
		if path != "" {
			a.restoreLoops(path)
		}
		a.startAgentPoller(stopAgents)
		a.startRemotes()
		a.startRoleRestore(stopAgents)
		a.focusCurrentPerspective()
		a.window.Invalidate()
		a.checkCurrentDirectory()
		if wd, err := os.Getwd(); err != nil {
			a.report(fmt.Errorf("working directory: %w", err))
		} else {
			a.openArgs(os.Args[1:], wd)
		}
	})
	return mygo.App.Run()
}
