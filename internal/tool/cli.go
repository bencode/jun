package tool

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

var errHelp = errors.New("help")

// commands are the words that may follow "tool", those parse takes.
var commands = []string{"help", "terminals", "watch", "screen", "open", "close", "back", "forward", "send", "message", "goal", "task", "run", "stop", "join", "leave", "loop"}

// openTargetPrefixes are the resource prefixes that "jun tool open" accepts.
var openTargetPrefixes = []string{"file:", "terminal:", "diff:", "project:", "perspective:"}

// OpenPathArgs tells whether args is "jun open <path...>" for local paths
// rather than a "jun tool open" invocation: "open" is followed by one or
// more arguments, none is a flag or carries a tool open resource prefix, and
// "open" itself is not a file or directory in wd. When so, it returns the
// paths after "open" and true.
func OpenPathArgs(args []string, wd string) ([]string, bool) {
	if len(args) < 2 || args[0] != "open" {
		return nil, false
	}
	if _, err := os.Stat(filepath.Join(wd, "open")); err == nil {
		return nil, false
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") || hasOpenTargetPrefix(arg) {
			return nil, false
		}
	}
	return args[1:], true
}

func hasOpenTargetPrefix(arg string) bool {
	for _, prefix := range openTargetPrefixes {
		if strings.HasPrefix(arg, prefix) {
			return true
		}
	}
	return false
}

// MistakenCommand tells, for the words jun was started with, how to run
// the tool command they look like when "tool" was left out, as "jun open
// file:x.md", or "": the app would take them as directories to open as
// projects, and the command would exit 0 though it ran nothing. A word
// that is a path in wd, as a directory named run, is not mistaken, and
// "jun open <path...>" without tool open prefixes or flags opens local
// paths directly.
func MistakenCommand(args []string, wd string) string {
	if len(args) == 0 || !slices.Contains(commands, args[0]) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(wd, args[0])); err == nil {
		return ""
	}
	if _, ok := OpenPathArgs(args, wd); ok {
		return ""
	}
	if args[0] == "open" {
		if len(args) == 1 {
			return openUsageHint
		}
		if _, err := parseOpen(args[1:]); err != nil {
			return openUsageHint
		}
	}
	words := make([]string, len(args))
	for i, w := range args {
		words[i] = shellQuote(w)
	}
	return fmt.Sprintf("jun: %q is a tool command; run it as:\n  \"$JUN_BIN\" tool %s\n", args[0], strings.Join(words, " "))
}

const openUsageHint = "jun: \"open\" is a tool command; run it as:\n" +
	"  \"$JUN_BIN\" tool open <target> [--in <perspective>] [--peek]\n" +
	"  targets: file:<path>, terminal:<id>, diff:<id>, project:<name>, perspective:<name>\n"

// shellQuote writes w for a shell to read back as one word.
func shellQuote(w string) string {
	if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=@,+%") == "" {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

// Main runs jun tool with args, the words after "tool", returning the
// exit status.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	req, err := parse(args, stdin)
	if errors.Is(err, errHelp) {
		io.WriteString(stdout, help)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "jun tool: %v\n%s\n", err, usage)
		return 2
	}
	path := getenv(EnvAPI)
	if path == "" {
		fmt.Fprintf(stderr, "jun tool: %s is not set: this command runs outside Jun's terminals. Ask the user to run this "+
			"in the Jun terminal your session runs in and paste what it prints, then set those variables for each command:\n  %s\n",
			EnvAPI, EnvCommand)
		return 1
	}
	if req.Op == OpWatch {
		fmt.Fprintf(stderr, "jun tool: %v\n", watch(path, stdout))
		return 1
	}
	if req.Op == OpUpdateTerminal && req.Name != nil || req.Mine || slices.Contains(GoalOps, req.Op) {
		req.Sessions = SessionsFrom(getenv)
	}
	if named := getenv(EnvTerminal); named != "" {
		if req.Caller, err = strconv.ParseUint(named, 10, 64); err != nil {
			fmt.Fprintf(stderr, "jun tool: %s=%q is not a terminal id: set it to what echo $%s prints in the terminal your session runs in\n",
				EnvTerminal, named, EnvTerminal)
			return 2
		}
	}
	resp, err := call(path, req)
	if err != nil {
		fmt.Fprintf(stderr, "jun tool: %v\n", err)
		return 1
	}
	if resp.Error != "" {
		fmt.Fprintf(stderr, "jun tool: %s\n", resp.Error)
		return 1
	}
	if err := output(stdout, req.Op, resp); err != nil {
		fmt.Fprintf(stderr, "jun tool: %v\n", err)
		return 1
	}
	return 0
}

// output writes what an op answers: text, an id, JSON, or what a change
// leaves pending.
func output(w io.Writer, op Op, resp Response) error {
	var err error
	if op == OpScreen {
		_, err = fmt.Fprint(w, resp.Screen)
		return err
	}
	if op == OpRun || op == OpLoop {
		_, err = fmt.Fprintln(w, resp.Terminal)
		return err
	}
	if op == OpMessage || op == OpAddGoal || op == OpAddTask {
		_, err = fmt.Fprintln(w, resp.Created)
		return err
	}
	var list any
	if op == OpTerminals {
		list = append([]Terminal{}, resp.Terminals...)
	} else if op == OpLoops {
		list = append([]Loop{}, resp.Loops...)
	} else if op == OpMessages {
		list = append([]Message{}, resp.Messages...)
	} else if op == OpRoles {
		list = append([]Role{}, resp.Roles...)
	} else if op == OpGoals {
		list = append([]Goal{}, resp.Goals...)
	} else if op == OpTasks {
		list = append([]Task{}, resp.Tasks...)
	} else if op == OpGoal || op == OpTask {
		list = struct {
			Goals []Goal `json:"goals"`
			Tasks []Task `json:"tasks"`
		}{append([]Goal{}, resp.Goals...), append([]Task{}, resp.Tasks...)}
	} else {
		if resp.Message != "" {
			_, err = fmt.Fprintln(w, resp.Message)
		}
		return err
	}
	out, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", out)
	return err
}

func call(path string, req Request) (resp Response, err error) {
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("cannot reach Jun at %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := conn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		return Response{}, err
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, answerError(err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return Response{}, answerError(err)
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return Response{}, fmt.Errorf("bad response: %w", err)
	}
	return resp, nil
}

func answerError(err error) error {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return errors.New("Jun did not answer")
	}
	return err
}
