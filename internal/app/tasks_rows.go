package app

import (
	"cmp"
	"slices"

	"github.com/bencode/jun/internal/goals"
)

// taskFolds is which folds of Tasks are open; they last while Jun runs.
type taskFolds struct {
	Ended      map[int]bool // goal → its ended tasks show
	EndedGoals bool         // the ended goals show
}

type taskRowKind string

const (
	rowGoal       taskRowKind = "goal"        // an open goal, or an ended one once shown
	rowTask       taskRowKind = "task"        // a task, under its goal or in Now
	rowEnded      taskRowKind = "ended"       // the fold of a goal's ended tasks
	rowEndedGoals taskRowKind = "ended-goals" // the fold of the ended goals
)

// taskRow is a row of Tasks.
type taskRow struct {
	Kind  taskRowKind
	Depth int        // a goal's in the tree; its tasks' and fold's one more
	Goal  goals.Goal // the goal of the row, or of its task or fold
	Task  goals.Task
	Count int  // what a fold holds
	Now   bool // a task in Now, which names its goal
}

// tasksTab is the tab Tasks shows, as layout.State keeps it.
type tasksTab string

const (
	tabNow   tasksTab = ""      // the tasks at work
	tabGoals tasksTab = "goals" // the goals and their tasks
)

// tasksTabs is the tabs, in the order they show.
var tasksTabs = []tasksTab{tabNow, tabGoals}

// taskRows is what the tab of Tasks lists, top to bottom. Now: the tasks
// at work, the most pressing first, then the longest at work. Goals: the
// open goals, each with its tasks to do and the fold of those ended; the
// fold of the ended goals, each with all its tasks.
func taskRows(b goals.Book, tab tasksTab, f taskFolds) []taskRow {
	all := goals.SelectTasks(b, goals.TaskFilter{All: true})
	task := func(t goals.Task, depth int, current bool) taskRow {
		g, _ := b.Goal(t.Goal)
		return taskRow{Kind: rowTask, Depth: depth, Goal: g, Task: t, Now: current}
	}
	if tab == tabNow {
		var rows []taskRow
		for _, t := range doingTasks(all) {
			rows = append(rows, task(t, 0, true))
		}
		return rows
	}
	of := func(goal int) []goals.Task {
		return slices.DeleteFunc(slices.Clone(all), func(t goals.Task) bool { return t.Goal != goal })
	}
	var rows []taskRow
	for _, g := range goals.SelectGoals(b, goals.GoalFilter{}) {
		d := len(b.Chain(g.ID)) - 1
		rows = append(rows, taskRow{Kind: rowGoal, Depth: d, Goal: g})
		tasks := of(g.ID)
		ended := slices.DeleteFunc(slices.Clone(tasks), func(t goals.Task) bool { return !taskEnded(t) })
		for _, t := range slices.DeleteFunc(tasks, taskEnded) {
			rows = append(rows, task(t, d+1, false))
		}
		if len(ended) == 0 {
			continue
		}
		rows = append(rows, taskRow{Kind: rowEnded, Depth: d + 1, Goal: g, Count: len(ended)})
		if f.Ended[g.ID] {
			for _, t := range ended {
				rows = append(rows, task(t, d+1, false))
			}
		}
	}
	closed := goals.SelectGoals(b, goals.GoalFilter{States: []goals.GoalState{goals.GoalDone, goals.GoalDropped}})
	if len(closed) == 0 {
		return rows
	}
	rows = append(rows, taskRow{Kind: rowEndedGoals, Count: len(closed)})
	if !f.EndedGoals {
		return rows
	}
	for _, g := range closed {
		rows = append(rows, taskRow{Kind: rowGoal, Goal: g})
		for _, t := range of(g.ID) {
			rows = append(rows, task(t, 1, false))
		}
	}
	return rows
}

// doingTasks is the tasks at work, P0 first, then those started earliest.
func doingTasks(tasks []goals.Task) []goals.Task {
	doing := slices.DeleteFunc(slices.Clone(tasks), func(t goals.Task) bool { return t.State != goals.TaskDoing })
	started := func(t goals.Task) int64 {
		if t.Started == nil {
			return 0
		}
		return t.Started.UnixNano()
	}
	slices.SortStableFunc(doing, func(x, y goals.Task) int {
		return cmp.Or(cmp.Compare(slices.Index(goals.Priorities, x.Priority), slices.Index(goals.Priorities, y.Priority)), cmp.Compare(started(x), started(y)))
	})
	return doing
}

func taskEnded(t goals.Task) bool { return t.State == goals.TaskDone || t.State == goals.TaskDropped }

// monthGroup is tasks of All Tasks that ended in one month, or that have
// not ended.
type monthGroup struct {
	Month string // "2026-11", or "" for not ended
	Tasks []goals.Task
}

// monthGroups puts the tasks not ended first, then those ended by month,
// the latest first; the tasks keep their order in each.
func monthGroups(tasks []goals.Task) []monthGroup {
	month := func(t goals.Task) string {
		if t.Ended == nil {
			return ""
		}
		return t.Ended.Local().Format("2006-01")
	}
	var months []string
	for _, t := range tasks {
		if m := month(t); !slices.Contains(months, m) {
			months = append(months, m)
		}
	}
	slices.SortFunc(months, func(x, y string) int {
		if x == "" || y == "" {
			return len(x) - len(y)
		}
		return cmp.Compare(y, x)
	})
	groups := make([]monthGroup, 0, len(months))
	for _, m := range months {
		groups = append(groups, monthGroup{Month: m, Tasks: slices.DeleteFunc(slices.Clone(tasks), func(t goals.Task) bool { return month(t) != m })})
	}
	return groups
}
