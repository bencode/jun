package app

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/terminal"
	"github.com/bencode/jun/internal/tool"
)

// loop is a command a terminal runs again and again, every interval
// after a run ends.
type loop struct {
	every      time.Duration
	command    string
	project    string
	dir        string
	statusFile string // runtimeDir/loop-<seq>; "" disables status file writes
}

// toolRun starts a terminal in the caller's project, or the one asked for,
// and types the command into its shell, which stays once the command ends,
// as resuming an agent session does. Shown in a tab only when asked, for
// the terminal the user is with. An agent that runs it is its lead.
func (a *app) toolRun(req tool.Request, callers []int) (terminal.ID, error) {
	if strings.TrimSpace(req.Command) == "" {
		return 0, errors.New("no command")
	}
	caller, err := a.toolCaller(callers, req.Caller)
	if req.Open {
		if err == nil {
			err = a.toolGuard(caller, nil)
		}
		if err != nil {
			return 0, err
		}
	}
	project, dir, err := a.runProject(req, caller)
	if err != nil {
		return 0, err
	}
	s, err := a.terminals.Create(project, dir, a.invalidate())
	if err != nil {
		return 0, err
	}
	if _, ok := a.agents[caller]; ok {
		a.leads[s.ID] = caller
	}
	s.Terminal.Send([]byte(req.Command + "\r"))
	if req.Open {
		a.revealSession(s.ID)
	}
	return s.ID, nil
}

// startLoop starts a terminal in project and dir running the command every
// interval, with no tab, and records it in a.loops.
func (a *app) startLoop(project, dir string, every time.Duration, command string) (terminal.ID, error) {
	statusFile := a.nextLoopStatusFile()
	s, err := a.terminals.CreateRunning(project, dir, loopProgram(every, command, statusFile), a.invalidate())
	if err != nil {
		return 0, err
	}
	a.loops[s.ID] = loop{every: every, command: command, project: project, dir: dir, statusFile: statusFile}
	return s.ID, nil
}

func (a *app) nextLoopStatusFile() string {
	if a.runtimeDir == "" {
		return ""
	}
	a.loopSeq++
	return filepath.Join(a.runtimeDir, fmt.Sprintf("loop-%d", a.loopSeq))
}

func removeLoopStatus(path string) {
	if path == "" {
		return
	}
	for _, p := range []string{path, path + ".tmp"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("Jun: remove loop status %q: %v", p, err)
		}
	}
}

// toolLoop starts a terminal of the caller's project running the command
// every interval, with no tab.
func (a *app) toolLoop(req tool.Request, callers []int) (terminal.ID, error) {
	if strings.TrimSpace(req.Command) == "" {
		return 0, errors.New("no command")
	}
	if err := tool.CheckEvery(req.Every); err != nil {
		return 0, err
	}
	caller, _ := a.toolCaller(callers, req.Caller) // none: the current project
	project, err := a.newTerminalProject(caller)
	if err != nil {
		return 0, err
	}
	id, err := a.startLoop(project, req.Dir, req.Every, req.Command)
	if err != nil {
		return 0, err
	}
	if err := a.saveLoops(); err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Loops not kept", "loop 未保存"), err))
	}
	return id, nil
}

// toolLoops lists the loops whose terminals run, forgetting the others.
func (a *app) toolLoops() []tool.Loop {
	before := len(a.loops)
	maps.DeleteFunc(a.loops, func(id terminal.ID, l loop) bool {
		s := a.terminals.Get(id)
		if s == nil || s.Exited() {
			delete(a.loopStates, id)
			removeLoopStatus(l.statusFile)
			return true
		}
		return false
	})
	if len(a.loops) != before {
		if err := a.saveLoops(); err != nil {
			a.report(fmt.Errorf("%s: %w", a.text("Loops not kept", "loop 未保存"), err))
		}
	}
	var result []tool.Loop
	for _, id := range slices.Sorted(maps.Keys(a.loops)) {
		l := a.loops[id]
		result = append(result, tool.Loop{ID: uint64(id), Every: everyLabel(l.every), Command: l.command,
			Project: l.project, Dir: l.dir})
	}
	return result
}

// toolCancelLoop ends the loop's process group, as closing its terminal
// would: the terminal then ends as a shell that exits does.
func (a *app) toolCancelLoop(id terminal.ID) error {
	s := a.terminals.Get(id)
	l, hasLoop := a.loops[id]
	if !hasLoop || s == nil || s.Exited() {
		if hasLoop {
			delete(a.loops, id)
			delete(a.loopStates, id)
			removeLoopStatus(l.statusFile)
			if err := a.saveLoops(); err != nil {
				a.report(fmt.Errorf("%s: %w", a.text("Loops not kept", "loop 未保存"), err))
			}
		}
		return fmt.Errorf("no loop %d", id)
	}
	pid, ok := s.ShellPID()
	if !ok {
		return fmt.Errorf("loop %d has not started", id)
	}
	if err := syscall.Kill(-pid, syscall.SIGHUP); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("end loop %d: %w", id, err)
	}
	delete(a.loops, id)
	delete(a.loopStates, id)
	removeLoopStatus(l.statusFile)
	if err := a.saveLoops(); err != nil {
		a.report(fmt.Errorf("%s: %w", a.text("Loops not kept", "loop 未保存"), err))
	}
	return nil
}

// runProject is the project and directory run starts its terminal in: the
// project asked for, whatever the case of its name, in its directory
// unless one is asked for; else the caller's, in the directory asked for.
func (a *app) runProject(req tool.Request, caller terminal.ID) (project, dir string, err error) {
	if req.Project == "" {
		project, err = a.newTerminalProject(caller)
		return project, req.Dir, err
	}
	i := slices.IndexFunc(a.state.Projects, func(p *layout.Project) bool { return strings.EqualFold(p.Name, req.Project) })
	if i < 0 {
		return "", "", fmt.Errorf("no project %s", req.Project)
	}
	p := a.state.Projects[i]
	return p.Name, cmp.Or(req.Dir, p.CWD), nil
}

// newTerminalProject is the project of the caller's terminal, else the
// current one.
func (a *app) newTerminalProject(caller terminal.ID) (string, error) {
	if s := a.terminals.Get(caller); s != nil {
		return s.ProjectName, nil
	}
	if p := a.state.CurrentProject(); p != nil {
		return p.Name, nil
	}
	return "", errors.New("no project")
}

func (a *app) invalidate() func() {
	if a.window == nil {
		return nil
	}
	return a.window.Invalidate
}

// loopProgram runs the command every interval after a run ends, with the
// user's shell as a script runs it, each run's time and exit status shown.
// When statusFile is non-empty, each transition is atomically written there as
// "<running|done> <startUnix> <endUnix> <exitCode>".
func loopProgram(every time.Duration, command, statusFile string) []string {
	const script = `printf '\033]0;loop %s: %s\007' "$2" "$3"
last_end=0
last_code=-1
while :; do
  start=$(date +%s)
  [ -n "$5" ] && printf 'running %s %s %s\n' "$start" "$last_end" "$last_code" > "$5.tmp" && mv -f "$5.tmp" "$5"
  printf '\n── %s · %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$3"
  "$4" -l -c "$3"
  last_code=$?
  last_end=$(date +%s)
  [ -n "$5" ] && printf 'done %s %s %d\n' "$start" "$last_end" "$last_code" > "$5.tmp" && mv -f "$5.tmp" "$5"
  printf '── exit %d · next in %s\n' "$last_code" "$2"
  sleep "$1"
done`
	return []string{"/bin/sh", "-c", script, "jun-loop", strconv.Itoa(int(every / time.Second)), everyLabel(every), command, terminal.UserShell(), statusFile}
}

// everyLabel writes an interval as it is typed: 5m, not 5m0s.
func everyLabel(every time.Duration) string {
	s := every.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
