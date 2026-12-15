package tool

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// recorder is a Jun that keeps the requests it gets, with the callers of
// the last, and answers as answer does.
func recorder(t *testing.T, answer func(Request) Response) (path string, got *[]Request, callers *[]int) {
	t.Helper()
	got, callers = &[]Request{}, &[]int{}
	path = serve(t, func(req Request, c []int) Response {
		*got, *callers = append(*got, req), c
		return answer(req)
	})
	return path, got, callers
}

// Terminal commands reach Jun from this process, with its ancestors, and
// print what it answers.
func TestTerminalCommandsOverTheSocket(t *testing.T) {
	path, recorded, recordedCallers := recorder(t, func(req Request) Response {
		if req.Op == OpScreen && req.Terminal == 9 {
			return Response{Error: "no terminal 9"}
		}
		if req.Op == OpScreen {
			return Response{Screen: "a\nb\n"}
		}
		if req.Op == OpClose {
			return Response{Message: "waiting for the user to confirm"}
		}
		if req.Op != OpTerminals {
			return Response{}
		}
		return Response{Terminals: []Terminal{{ID: 3, Project: "Jun", Agent: "claude", Status: "idle", Self: true}}}
	})
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode: %v %v", info, err)
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(path, "terminals")
	var terminals []Terminal
	if err := json.Unmarshal([]byte(out), &terminals); code != 0 || err != nil || len(terminals) != 1 || !terminals[0].Self {
		t.Fatalf("terminals: %d %q %v", code, out, err)
	}
	// The caller is this process, by the system's word, with its ancestors
	// before launchd.
	ppid := os.Getppid()
	callers := *recordedCallers
	if len(callers) == 0 || callers[0] != os.Getpid() || ppid > 1 && !slices.Contains(callers, ppid) {
		t.Fatalf("callers %v, want %d then its ancestors", callers, os.Getpid())
	}
	if code, out, _ := run(path, "screen", "3", "--lines", "2"); code != 0 || out != "a\nb\n" {
		t.Fatalf("screen: %d %q", code, out)
	}
	if code, _, stderr := run(path, "screen", "9"); code != 1 || stderr != "jun tool: no terminal 9\n" {
		t.Fatalf("refused: %d %q", code, stderr)
	}
	if code, out, _ := run(path, "open", "diff:7", "--in", " Review "); code != 0 || out != "" {
		t.Fatalf("open: %d %q", code, out)
	}
	if code, out, _ := run(path, "close", "perspective:Review"); code != 0 || out != "waiting for the user to confirm\n" {
		t.Fatalf("close: %d %q", code, out)
	}
	if code, out, _ := run(path, "back"); code != 0 || out != "" {
		t.Fatalf("back: %d %q", code, out)
	}
	// A caller outside Jun's terminals names its own, from JUN_TERMINAL.
	named := func(value string) (int, string) {
		var stderr bytes.Buffer
		code := Main([]string{"back"}, strings.NewReader(""), &bytes.Buffer{}, &stderr, func(name string) string {
			return map[string]string{EnvAPI: path, EnvTerminal: value}[name]
		})
		return code, stderr.String()
	}
	if code, stderr := named("5"); code != 0 {
		t.Fatalf("named terminal: %d %q", code, stderr)
	}
	if code, stderr := named("five"); code != 2 || !strings.Contains(stderr, "is not a terminal id") {
		t.Fatalf("a name that is no id: %d %q", code, stderr)
	}
	if code, _, _ := run(path, "send", "3", "a\nb\n"); code != 0 {
		t.Fatalf("send: %d", code)
	}
	if code, _, _ := runWith(path, "x\n", "send", "3", "-"); code != 0 {
		t.Fatalf("send from standard input: %d", code)
	}
	if code, _, _ := run(path, "send", " Euler ", "hi"); code != 0 {
		t.Fatalf("send by name: %d", code)
	}
	if code, _, _ := runWith(path, "y\n", "send", "达芬奇", "-"); code != 0 {
		t.Fatalf("send by name from standard input: %d", code)
	}
	if code, out, _ := run(path, "stop", "7"); code != 0 || out != "" {
		t.Fatalf("stop by id: %d %q", code, out)
	}
	if code, out, _ := run(path, "stop", " Euler "); code != 0 || out != "" {
		t.Fatalf("stop by name: %d %q", code, out)
	}
	for _, bad := range [][]string{
		{"send", "0", "hi"}, {"send", " ", "hi"}, {"send", "a\nb", "hi"},
		{"stop"}, {"stop", "0"}, {"stop", "--help"}, {"stop", "a", "b"},
	} {
		if code, _, _ := run(path, bad...); code != 2 {
			t.Fatalf("bad command %v: code %d, want 2", bad, code)
		}
	}
	if got := MistakenCommand([]string{"stop", "Euler"}, t.TempDir()); !strings.Contains(got, `tool stop Euler`) {
		t.Fatalf("MistakenCommand stop = %q", got)
	}
	if code, out, _ := run(path, "open", "file:docs/a.md"); code != 0 || out != "" {
		t.Fatalf("open file: %d %q", code, out)
	}
	localFile := filepath.Join(t.TempDir(), "design.md")
	if err := os.WriteFile(localFile, []byte("# hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run(path, "open", localFile); code != 0 || out != "" {
		t.Fatalf("open abs path: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := run(path, "open", "cli.go"); code != 0 || out != "" {
		t.Fatalf("open rel path: %d %q %q", code, out, errOut)
	}
	for _, badOpen := range []string{filepath.Join(t.TempDir(), "missing.md"), t.TempDir()} {
		if code, _, _ := run(path, "open", badOpen); code != 2 {
			t.Fatalf("open %q: code %d, want 2", badOpen, code)
		}
	}
	got := *recorded
	want := []Request{{Op: OpTerminals}, {Op: OpScreen, Terminal: 3, Lines: 2}, {Op: OpScreen, Terminal: 9, Lines: DefaultLines},
		{Op: OpOpen, Target: &Target{Kind: TargetDiff, ID: 7}, In: "Review"},
		{Op: OpClose, Target: &Target{Kind: TargetPerspective, Name: "Review"}}, {Op: OpBack}, {Op: OpBack, Caller: 5},
		{Op: OpSend, Terminal: 3, Text: "a\nb"}, {Op: OpSend, Terminal: 3, Text: "x"},
		{Op: OpSend, Name: ptr("Euler"), Text: "hi"}, {Op: OpSend, Name: ptr("达芬奇"), Text: "y"},
		{Op: OpStop, Terminal: 7}, {Op: OpStop, Name: ptr("Euler")},
		{Op: OpOpen, Target: &Target{Kind: TargetFile, Name: filepath.Join(here, "docs", "a.md")}},
		{Op: OpOpen, Target: &Target{Kind: TargetFile, Name: localFile}},
		{Op: OpOpen, Target: &Target{Kind: TargetFile, Name: filepath.Join(here, "cli.go")}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests %+v", got)
	}

	// A second Jun on the socket is refused while the first answers.
	if _, err := Start(path, nil, nil); err == nil || !strings.Contains(err.Error(), "another Jun") {
		t.Fatalf("second server: %v", err)
	}
}

// message sends, lists, updates and deletes messages, its text from the
// argument or standard input.
func TestMessageCommandsOverTheSocket(t *testing.T) {
	path, recorded, _ := recorder(t, func(req Request) Response {
		if req.Op == OpMessage {
			return Response{Created: 7}
		}
		if req.Op == OpMessages {
			return Response{Messages: []Message{{ID: 7, Kind: MessageAsk, Link: "terminal:3", Replies: []Reply{{Text: "Answered"}}}}}
		}
		return Response{}
	})
	if code, out, _ := run(path, "message", "--title", "Asks", "--kind", "ask", "--link", "terminal:3", "It waits"); code != 0 || out != "7\n" {
		t.Fatalf("message: %d %q", code, out)
	}
	var messages []Message
	if code, out, _ := run(path, "message"); code != 0 || json.Unmarshal([]byte(out), &messages) != nil || len(messages) != 1 || messages[0].Replies[0].Text != "Answered" {
		t.Fatalf("messages: %d %q", code, out)
	}
	if code, out, _ := run(path, "message", "update", "7", "--kind", "done", "Answered"); code != 0 || out != "" {
		t.Fatalf("update: %d %q", code, out)
	}
	if code, _, _ := run(path, "message", "update", "7", "--kind", "done"); code != 0 {
		t.Fatalf("update of the kind alone: %d", code)
	}
	if code, _, _ := runWith(path, "a\nb\n", "message", "update", "7", "-"); code != 0 {
		t.Fatalf("update from standard input: %d", code)
	}
	if code, _, _ := run(path, "message", "update"); code != 0 {
		t.Fatalf("the one word update is a text: %d", code)
	}
	if code, out, _ := run(path, "message", "delete", "7"); code != 0 || out != "" {
		t.Fatalf("delete: %d %q", code, out)
	}
	if code, _, _ := run(path, "message", "delete"); code != 0 {
		t.Fatalf("the one word delete is a text: %d", code)
	}
	if code, _, _ := run(path, "message", "--title", "Done"); code != 0 {
		t.Fatalf("message with a title alone: %d", code)
	}
	if code, _, _ := run(path, "message", "-- deploy failed"); code != 0 {
		t.Fatalf("message starting with dashes: %d", code)
	}
	if code, _, _ := runWith(path, "\n", "message", "--title", "Quiet", "-"); code != 0 {
		t.Fatalf("a title over an empty standard input: %d", code)
	}
	if code, _, _ := runWith(path, "a\nb\n", "message", "-"); code != 0 {
		t.Fatalf("message from standard input: %d", code)
	}
	got := *recorded
	want := []Request{{Op: OpMessage, Title: "Asks", Kind: MessageAsk, Target: &Target{Kind: TargetTerminal, ID: 3}, Text: "It waits"},
		{Op: OpMessages}, {Op: OpUpdateMessage, Message: 7, Kind: MessageDone, Text: "Answered"}, {Op: OpUpdateMessage, Message: 7, Kind: MessageDone},
		{Op: OpUpdateMessage, Message: 7, Text: "a\nb"}, {Op: OpMessage, Text: "update"},
		{Op: OpDeleteMessage, Message: 7}, {Op: OpMessage, Text: "delete"},
		{Op: OpMessage, Title: "Done"}, {Op: OpMessage, Text: "-- deploy failed"}, {Op: OpMessage, Title: "Quiet"}, {Op: OpMessage, Text: "a\nb"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests %+v", got)
	}
}

// run, join, leave and loop send their commands, run and loop with the
// directory they run in.
func TestRunAndLoopCommandsOverTheSocket(t *testing.T) {
	path, recorded, _ := recorder(t, func(req Request) Response {
		if req.Op == OpRun || req.Op == OpLoop {
			return Response{Terminal: 12}
		}
		if req.Op == OpLoops {
			return Response{Loops: []Loop{{ID: 12, Every: "5m", Command: "echo hi"}}}
		}
		return Response{}
	})
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if code, out, _ := run(path, "run", "--open", "codex", "--full-auto"); code != 0 || out != "12\n" {
		t.Fatalf("run: %d %q", code, out)
	}
	for _, args := range [][]string{{"run", "--project", " Web ", "codex"}, {"run", "--project", "web", "--dir", "sub", "codex"}} {
		if code, out, _ := run(path, args...); code != 0 || out != "12\n" {
			t.Fatalf("%q: %d %q", args, code, out)
		}
	}
	for _, args := range [][]string{{"join", "3"}, {"leave"}} {
		if code, out, _ := run(path, args...); code != 0 || out != "" {
			t.Fatalf("%q: %d %q", args, code, out)
		}
	}
	if code, out, _ := run(path, "loop", "5m", "--dir", "sub", "echo", "hi"); code != 0 || out != "12\n" {
		t.Fatalf("loop: %d %q", code, out)
	}
	var loops []Loop
	if code, out, _ := run(path, "loop"); code != 0 || json.Unmarshal([]byte(out), &loops) != nil || len(loops) != 1 {
		t.Fatalf("loops: %d %q", code, out)
	}
	if code, out, _ := run(path, "loop", "cancel", "12"); code != 0 || out != "" {
		t.Fatalf("loop cancel: %d %q", code, out)
	}
	got := *recorded
	want := []Request{{Op: OpRun, Command: "codex --full-auto", Dir: here, Open: true},
		{Op: OpRun, Command: "codex", Project: "Web"}, {Op: OpRun, Command: "codex", Project: "web", Dir: filepath.Join(here, "sub")},
		{Op: OpJoin, Terminal: 3}, {Op: OpLeave},
		{Op: OpLoop, Command: "echo hi", Dir: filepath.Join(here, "sub"), Every: 5 * time.Minute},
		{Op: OpLoops}, {Op: OpCancelLoop, Terminal: 12}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests %+v", got)
	}
}

// terminals update names terminals and sets their timers, a name with the
// caller's agent sessions; roles lists roles in each of its forms.
func TestTerminalUpdateAndRolesOverTheSocket(t *testing.T) {
	path, recorded, _ := recorder(t, func(req Request) Response {
		if req.Op == OpRoles {
			return Response{Roles: []Role{{Name: "欧拉", Count: 1, Last: &RoleSession{Agent: "codex", ID: "t1"}}}}
		}
		return Response{}
	})
	for _, args := range [][]string{{"terminals", "update", "3", "--name", " 达芬奇 "}, {"terminals", "update", "3", "--name", ""},
		{"terminals", "update", "3", "--text", "看看新工单", "--every", "30m", "--name", "欧拉"}, {"terminals", "update", "3", "--no-timer"},
		{"terminals", "update", "3", "--lead", "5", "--name", "欧拉"}, {"terminals", "update", "3", "--no-lead", "--no-timer"}} {
		if code, out, _ := run(path, args...); code != 0 || out != "" {
			t.Fatalf("%q: %d %q", args, code, out)
		}
	}
	// A name goes with the caller's agent sessions, as their variables tell.
	withSessions := func(args ...string) int {
		return Main(args, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(name string) string {
			return map[string]string{EnvAPI: path, "CODEX_THREAD_ID": "t1", "CODEX_HOME": "/h/codex", "CLAUDE_CODE_SESSION_ID": "c1",
				"PI_SESSION_ID": "p1", "PI_SESSION_FILE": "/h/pi/p1.jsonl",
				"ANTIGRAVITY_CONVERSATION_ID": "a1", "ANTIGRAVITY_APP_DATA_DIR": "/h/agy"}[name]
		})
	}
	if withSessions("terminals", "update", "3", "--name", "欧拉") != 0 || withSessions("terminals", "update", "3", "--every", "5m") != 0 {
		t.Fatal("update with sessions")
	}
	var roles []Role
	if code, out, _ := run(path, "roles"); code != 0 || json.Unmarshal([]byte(out), &roles) != nil || len(roles) != 1 || roles[0].Last.ID != "t1" {
		t.Fatalf("roles: %d %q", code, out)
	}
	for _, args := range [][]string{{"roles", " 欧拉 "}, {"roles", "欧拉", "--limit", "3"}, {"roles", "--open"}, {"roles", "--team", "欧拉"}} {
		if code, _, _ := run(path, args...); code != 0 {
			t.Fatalf("%q: %d", args, code)
		}
	}
	if withSessions("roles", "--mine") != 0 {
		t.Fatal("roles --mine")
	}
	sessions := Sessions{Claude: AgentSession{ID: "c1"}, Codex: AgentSession{ID: "t1", Home: "/h/codex"},
		Pi: AgentSession{ID: "p1", Path: "/h/pi/p1.jsonl"}, Agy: AgentSession{ID: "a1", Home: "/h/agy"}}
	got := *recorded
	want := []Request{{Op: OpUpdateTerminal, Terminal: 3, Name: ptr("达芬奇")}, {Op: OpUpdateTerminal, Terminal: 3, Name: ptr("")},
		{Op: OpUpdateTerminal, Terminal: 3, Name: ptr("欧拉"), Every: 30 * time.Minute, Text: "看看新工单"},
		{Op: OpUpdateTerminal, Terminal: 3, NoTimer: true},
		{Op: OpUpdateTerminal, Terminal: 3, Name: ptr("欧拉"), Lead: 5}, {Op: OpUpdateTerminal, Terminal: 3, NoTimer: true, NoLead: true},
		{Op: OpUpdateTerminal, Terminal: 3, Name: ptr("欧拉"), Sessions: sessions},
		{Op: OpUpdateTerminal, Terminal: 3, Every: 5 * time.Minute},
		{Op: OpRoles}, {Op: OpRoles, Name: ptr("欧拉"), Limit: DefaultRoleSessions}, {Op: OpRoles, Name: ptr("欧拉"), Limit: 3},
		{Op: OpRoles, Away: true}, {Op: OpRoles, Team: ptr("欧拉")},
		{Op: OpRoles, Mine: true, Limit: DefaultRoleSessions, Sessions: sessions}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requests %+v", got)
	}
}
