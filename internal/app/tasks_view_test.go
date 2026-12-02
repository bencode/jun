package app

import (
	"path/filepath"
	"testing"

	"github.com/bencode/jun/internal/goals"
	"github.com/bencode/jun/internal/layout"
	"github.com/bencode/jun/internal/tool"
	"github.com/egoist/mygo/ui"
)

// tasksApp has a task to do, linked to a file of the project.
func tasksApp(t *testing.T) (*app, *ui.Tester, string) {
	t.Helper()
	a, tt := globalApp(t)
	notes := writeFile(t, filepath.Join(a.state.CurrentProject().CWD, "notes.md"))
	a.goals = goals.Book{
		LastGoal: 1, LastTask: 1,
		Goals: []goals.Goal{{ID: 1, Title: "Ship the views", Outcome: "Merged", State: goals.GoalOpen}},
		Tasks: []goals.Task{{ID: 1, Goal: 1, Title: "Write the notes", Link: "file:" + notes, Project: "Jun", State: goals.TaskTodo}},
	}
	tt.Frame()
	return a, tt, notes
}

func TestAClickChoosesATaskAndReturnOpensIt(t *testing.T) {
	a, tt, notes := tasksApp(t)
	a.toggleGlobalView(a.globalOf(layout.ViewTasks).ID)
	tt.Frame()
	if !tt.HasText("No task is at work.") {
		t.Fatalf("Now shows %v", tt.Texts())
	}
	click(t, tt, "Goals 1")
	tt.Frame()
	if a.state.TasksTab != string(tabGoals) {
		t.Fatalf("tab %q after clicking Goals", a.state.TasksTab)
	}
	click(t, tt, "Write the notes")
	tt.Frame()
	if a.selectedTask != 1 || len(fileTabs(a, notes)) != 0 {
		t.Fatalf("chose T%d, file tabs %v", a.selectedTask, fileTabs(a, notes))
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(fileTabs(a, notes)) != 1 {
		t.Fatal("↩ did not open the task's link")
	}
}

func TestAMessagesTaskShowsInTasks(t *testing.T) {
	a, tt, notes := tasksApp(t)
	link(t, a, a.terminals.All()[0], "Notes drafted", target(tool.TargetFile, 0, notes))
	a.messages[len(a.messages)-1].Task = 1
	tt.Frame()
	click(t, tt, "T1 Write the notes")
	tt.Frame()
	if !a.globalOf(layout.ViewTasks).Show || a.state.TasksTab != string(tabGoals) || a.selectedTask != 1 || len(fileTabs(a, notes)) != 0 {
		t.Fatalf("Tasks shown %v, chose T%d, file tabs %v", a.globalOf(layout.ViewTasks).Show, a.selectedTask, fileTabs(a, notes))
	}
}

// allTasksTabs counts the All Tasks tabs of the perspective.
func allTasksTabs(a *app) int {
	n := 0
	for _, r := range a.perspectiveTabRegions() {
		for _, v := range r.Views {
			if v.Kind == layout.ViewAllTasks {
				n++
			}
		}
	}
	return n
}

func TestTheMenuOfTasksOpensAllTasks(t *testing.T) {
	a, tt, _ := tasksApp(t)
	a.toggleGlobalView(a.globalOf(layout.ViewTasks).ID)
	tt.Frame()
	click(t, tt, "Tasks menu")
	if err := tt.ChooseMenuItem("All Tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if allTasksTabs(a) != 1 {
		t.Fatal("the menu of Tasks did not open All Tasks")
	}
	// Tasks first, its item joins Global's menu, which no other ⋯ shadows.
	a.toggleGlobalView(a.globalOf(layout.ViewAgents).ID)
	for _, r := range a.perspectiveTabRegions() {
		for _, v := range r.Views {
			if v.Kind == layout.ViewAllTasks {
				a.closeView(r.ID, v.ID)
			}
		}
	}
	tt.Frame()
	if tt.HasText("Tasks menu") {
		t.Fatal("Tasks first has a menu of its own")
	}
	menu(t, tt, a, a.state.Global, "All Tasks")
	tt.Frame()
	if allTasksTabs(a) != 1 {
		t.Fatal("Global's menu did not open All Tasks")
	}
}

func TestAnUnknownTasksTabShowsNow(t *testing.T) {
	a, tt, _ := tasksApp(t)
	a.state.TasksTab = "later"
	a.toggleGlobalView(a.globalOf(layout.ViewTasks).ID)
	tt.Frame()
	if a.shownTasksTab() != tabNow || !tt.HasText("No task is at work.") {
		t.Fatalf("tab %q shows %v", a.shownTasksTab(), tt.Texts())
	}
}

func TestAllTasksOpensOnce(t *testing.T) {
	a, tt, _ := tasksApp(t)
	a.openAllTasks()
	tt.Frame()
	a.openAllTasks()
	tt.Frame()
	if allTasksTabs(a) != 1 || !tt.HasText("Write the notes") {
		t.Fatalf("%d All Tasks tabs; shows %v", allTasksTabs(a), tt.Texts())
	}
}
