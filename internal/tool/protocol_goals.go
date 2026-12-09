package tool

import "time"

// GoalOps change the goals and tasks: the caller's sessions go with them,
// for a task to record the agent's.
var GoalOps = []Op{OpAddGoal, OpUpdateGoal, OpDeleteGoal, OpAddTask, OpUpdateTask, OpDeleteTask}

// Item is what goal and task add and update set: nil leaves a field as it
// is, "" clears an optional one. Link is file:<absolute path> or
// project:<name>, the resources that last.
type Item struct {
	ID       int     `json:"id,omitempty"`
	Parent   *int    `json:"parent,omitempty"` // a goal's, 0 for none
	Goal     *int    `json:"goal,omitempty"`   // a task's
	Title    *string `json:"title,omitempty"`
	Outcome  *string `json:"outcome,omitempty"`
	Text     *string `json:"text,omitempty"`
	Link     *string `json:"link,omitempty"`
	Due      *string `json:"due,omitempty"`
	Period   *string `json:"period,omitempty"`
	Project  *string `json:"project,omitempty"`
	Owner    *string `json:"owner,omitempty"`
	State    *string `json:"state,omitempty"`
	Priority *string `json:"priority,omitempty"` // a task's: P0, P1 or P2
	Rank     int     `json:"rank,omitempty"`     // the place among its siblings, from 1
}

// Filter picks goals or tasks: those not ended, unless All or States says;
// the others narrow it.
type Filter struct {
	All     bool     `json:"all,omitempty"`
	States  []string `json:"states,omitempty"`
	Owner   string   `json:"owner,omitempty"`
	Project string   `json:"project,omitempty"`
	Goal    int      `json:"goal,omitempty"` // that goal's tasks and those under it
	Match   string   `json:"match,omitempty"`
}

// Goal is a goal as goal and task give it.
type Goal struct {
	ID      int        `json:"id"`
	Parent  int        `json:"parent,omitempty"`
	Title   string     `json:"title"`
	Outcome string     `json:"outcome"`
	Text    string     `json:"text,omitempty"`
	Link    string     `json:"link,omitempty"`
	Due     string     `json:"due,omitempty"`
	Period  string     `json:"period,omitempty"`
	State   string     `json:"state"`
	Created time.Time  `json:"createdAt"`
	Ended   *time.Time `json:"endedAt,omitempty"`
}

// Task is a task as task gives it; a list leaves out its text and
// sessions.
type Task struct {
	ID       int           `json:"id"`
	Goal     int           `json:"goal"`
	Title    string        `json:"title"`
	Outcome  string        `json:"outcome,omitempty"`
	Text     string        `json:"text,omitempty"`
	Link     string        `json:"link,omitempty"`
	Project  string        `json:"project,omitempty"`
	Owner    string        `json:"owner,omitempty"`
	State    string        `json:"state"`
	Priority string        `json:"priority,omitempty"` // P0 or P1; none is P2
	Created  time.Time     `json:"createdAt"`
	Started  *time.Time    `json:"startedAt,omitempty"`
	Ended    *time.Time    `json:"endedAt,omitempty"`
	Sessions []TaskSession `json:"sessions,omitempty"`
}

// TaskSession is an agent's session that touched a task.
type TaskSession struct {
	Role   string    `json:"role,omitempty"` // its role then
	Agent  string    `json:"agent"`
	ID     string    `json:"id"`
	Home   string    `json:"home,omitempty"`
	Dir    string    `json:"dir"`
	At     time.Time `json:"at"` // when it first touched the task
	Resume string    `json:"resume,omitempty"`
}
