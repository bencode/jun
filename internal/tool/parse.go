package tool

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func parse(args []string, stdin io.Reader) (Request, error) {
	if len(args) == 0 {
		return Request{}, errors.New("no command")
	}
	command, rest := args[0], args[1:]
	if command == "help" && len(rest) == 0 {
		return Request{}, errHelp
	}
	if command == "terminals" {
		if len(rest) == 0 {
			return Request{Op: OpTerminals}, nil
		}
		return parseUpdateTerminal(rest)
	}
	if command == "roles" {
		return parseRoles(rest)
	}
	if command == "watch" && len(rest) == 0 {
		return Request{Op: OpWatch}, nil
	}
	if command == "leave" && len(rest) == 0 {
		return Request{Op: OpLeave}, nil
	}
	if command == "join" {
		return parseJoin(rest)
	}
	if (command == "back" || command == "forward") && len(rest) == 0 {
		return Request{Op: Op(command)}, nil
	}
	if command == "open" && len(rest) > 0 {
		return parseOpen(rest)
	}
	if command == "close" && len(rest) == 1 {
		return parseClose(rest[0])
	}
	if command == "send" {
		return parseSend(rest, stdin)
	}
	if command == "message" {
		return parseMessage(rest, stdin)
	}
	if command == "goal" {
		return parseGoal(rest, stdin)
	}
	if command == "task" {
		return parseTask(rest, stdin)
	}
	if command == "run" {
		return parseRun(rest)
	}
	if command == "stop" {
		return parseStop(rest)
	}
	if command == "loop" {
		return parseLoop(rest)
	}
	if command == "screen" {
		return parseScreen(rest)
	}
	return Request{}, fmt.Errorf("unknown command or arguments: %q", args)
}

// terminalID reads a terminal's id: a positive integer.
func terminalID(arg string) (uint64, error) {
	id, err := strconv.ParseUint(arg, 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("terminal id must be a positive integer: %q", arg)
	}
	return id, nil
}

// parseRemoteRef reads a remote herdr agent target: <machine>/<pane_id|name>.
func parseRemoteRef(arg string) (*RemoteRef, bool, error) {
	s := strings.TrimSpace(arg)
	machine, target, ok := strings.Cut(s, "/")
	if !ok {
		return nil, false, nil
	}
	if machine == "" || target == "" || strings.ContainsAny(machine, " \t\r\n") || strings.ContainsAny(target, "\r\n") {
		return nil, true, fmt.Errorf("remote target must be <machine>/<pane-or-name>: %q", arg)
	}
	return &RemoteRef{Machine: machine, Target: target}, true, nil
}

// parseTerminalRef reads a terminal id (positive integer) or name.
func parseTerminalRef(arg string) (id uint64, name string, err error) {
	s := strings.TrimSpace(arg)
	if s == "" {
		return 0, "", errors.New("terminal id or name is required")
	}
	if !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		id, err := terminalID(s)
		return id, "", err
	}
	if err := CheckName(s); err != nil {
		return 0, "", err
	}
	return 0, s, nil
}

func parseJoin(args []string) (Request, error) {
	if len(args) != 1 {
		return Request{}, errors.New("join takes the terminal id of the agent to be led by")
	}
	id, err := terminalID(args[0])
	if err != nil {
		return Request{}, err
	}
	return Request{Op: OpJoin, Terminal: id}, nil
}

func parseScreen(args []string) (Request, error) {
	if len(args) != 1 && (len(args) != 3 || args[1] != "--lines") {
		return Request{}, fmt.Errorf("screen takes a terminal id or <machine>/<pane|name> and optionally --lines N")
	}
	lines := DefaultLines
	var err error
	if len(args) == 3 {
		lines, err = strconv.Atoi(args[2])
		if err != nil || lines < 1 || lines > MaxLines {
			return Request{}, fmt.Errorf("--lines must be 1 to %d: %q", MaxLines, args[2])
		}
	}
	if ref, ok, err := parseRemoteRef(args[0]); ok {
		if err != nil {
			return Request{}, err
		}
		return Request{Op: OpScreen, Remote: ref, Lines: lines}, nil
	}
	id, err := terminalID(args[0])
	if err != nil {
		return Request{}, err
	}
	return Request{Op: OpScreen, Terminal: id, Lines: lines}, nil
}

func parseOpen(args []string) (Request, error) {
	target, err := parseTarget(args[0])
	if err != nil {
		if info, statErr := os.Stat(args[0]); statErr == nil && info.Mode().IsRegular() {
			if path, absErr := filepath.Abs(args[0]); absErr == nil {
				target, err = Target{Kind: TargetFile, Name: path}, nil
			}
		}
	}
	if err != nil {
		return Request{}, err
	}
	req := Request{Op: OpOpen, Target: &target}
	if target.Kind == TargetPeek {
		return Request{}, errors.New("open takes no peek: open terminal:<id> --peek peeks a terminal")
	}
	if target.Kind == TargetRole {
		return Request{}, errors.New("open takes no role: a role is a message's link")
	}
	for rest := args[1:]; len(rest) > 0; {
		flag := rest[0]
		if flag == "--peek" && target.Kind == TargetTerminal && !req.Peek {
			req.Peek, rest = true, rest[1:]
			continue
		}
		if flag == "--in" && target.Kind == TargetDiff && req.In == "" && len(rest) > 1 && strings.TrimSpace(rest[1]) != "" {
			req.In, rest = strings.TrimSpace(rest[1]), rest[2:]
			continue
		}
		return Request{}, fmt.Errorf("%s takes no %q: --peek goes with terminal:, --in <perspective> with diff:, once each", args[0], flag)
	}
	return req, nil
}

func parseSend(args []string, stdin io.Reader) (Request, error) {
	if len(args) != 2 {
		return Request{}, errors.New("send takes a terminal id, name or <machine>/<pane|name> and a text, or - for standard input")
	}
	text, err := readText(args[1], stdin, MaxText)
	if err != nil {
		return Request{}, err
	}
	if ref, ok, err := parseRemoteRef(args[0]); ok {
		if err != nil {
			return Request{}, err
		}
		return Request{Op: OpSend, Remote: ref, Text: text}, nil
	}
	id, name, err := parseTerminalRef(args[0])
	if err != nil {
		return Request{}, err
	}
	req := Request{Op: OpSend, Terminal: id, Text: text}
	if name != "" {
		req.Name = &name
	}
	return req, nil
}

func parseStop(args []string) (Request, error) {
	if len(args) != 1 || isFlag(args[0]) {
		return Request{}, errors.New("stop takes a terminal id, name or <machine>/<pane|name>")
	}
	if ref, ok, err := parseRemoteRef(args[0]); ok {
		if err != nil {
			return Request{}, err
		}
		return Request{Op: OpStop, Remote: ref}, nil
	}
	id, name, err := parseTerminalRef(args[0])
	if err != nil {
		return Request{}, err
	}
	req := Request{Op: OpStop, Terminal: id}
	if name != "" {
		req.Name = &name
	}
	return req, nil
}

func parseEvery(every string) (time.Duration, error) {
	d, err := time.ParseDuration(every)
	if err == nil {
		err = CheckEvery(d)
	}
	if err != nil {
		return 0, fmt.Errorf("interval must be whole seconds, at least %s, as 90s, 5m or 1h: %q", MinEvery, every)
	}
	return d, nil
}

// CheckEvery tells whether a loop or a timer can go so often.
func CheckEvery(every time.Duration) error {
	if every < MinEvery || every%time.Second != 0 {
		return fmt.Errorf("interval must be whole seconds, at least %s", MinEvery)
	}
	return nil
}

// isFlag tells a mistyped option from a text, which has spaces.
func isFlag(arg string) bool {
	return strings.HasPrefix(arg, "--") && !strings.Contains(arg, " ") || arg == "-h"
}

var errBlank = errors.New("text must not be blank")

// readText is the text argument, or standard input for -, without the line
// breaks at its end.
func readText(arg string, stdin io.Reader, limit int) (string, error) {
	text := arg
	if text == "-" {
		// A line break at the end may come beyond the limit, as it goes; read
		// one byte more than that allows, to tell a longer text.
		const room = len("\r\n")
		b, err := io.ReadAll(io.LimitReader(stdin, int64(limit+room+1)))
		if err != nil {
			return "", fmt.Errorf("read standard input: %w", err)
		}
		if len(b) > limit+room {
			return "", fmt.Errorf("text must be at most %d bytes", limit)
		}
		text = string(b)
	}
	text = strings.TrimRight(text, "\r\n")
	if strings.TrimSpace(text) == "" {
		return "", errBlank
	}
	if len(text) > limit {
		return "", fmt.Errorf("text must be at most %d bytes", limit)
	}
	return text, nil
}

func parseClose(arg string) (Request, error) {
	target, err := parseTarget(arg)
	if err != nil {
		return Request{}, err
	}
	if target.Kind == TargetProject || target.Kind == TargetRole {
		return Request{}, fmt.Errorf("close takes no %s", target.Kind)
	}
	return Request{Op: OpClose, Target: &target}, nil
}

// targetKinds are the kind:value prefixes parseTarget recognizes.
var targetKinds = []TargetKind{TargetTerminal, TargetDiff, TargetProject, TargetPerspective, TargetFile, TargetRole}

// parseTarget reads kind:value, or peek.
func parseTarget(arg string) (Target, error) {
	if arg == string(TargetPeek) {
		return Target{Kind: TargetPeek}, nil
	}
	kind, value, ok := strings.Cut(arg, ":")
	target := Target{Kind: TargetKind(kind)}
	if !ok || !slices.Contains(targetKinds, target.Kind) {
		return Target{}, fmt.Errorf("target must be terminal:<id>, diff:<id>, file:<path>, project:<name>, perspective:<name>, role:<name> or peek: %q", arg)
	}
	if target.Kind == TargetFile {
		if value == "" {
			return Target{}, errors.New("file needs a path")
		}
		path, err := filepath.Abs(value)
		if err != nil {
			return Target{}, err
		}
		target.Name = path
		return target, nil
	}
	if target.Kind == TargetProject || target.Kind == TargetPerspective || target.Kind == TargetRole {
		target.Name = strings.TrimSpace(value)
		if target.Name == "" {
			return Target{}, fmt.Errorf("%s needs a name", kind)
		}
		return target, nil
	}
	id, err := terminalID(value)
	if err != nil {
		return Target{}, err
	}
	target.ID = id
	return target, nil
}
