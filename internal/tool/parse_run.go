package tool

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

func parseRun(args []string) (Request, error) {
	req := Request{Op: OpRun}
	if err := parseCommand(args, &req, true); err != nil {
		return Request{}, err
	}
	return req, nil
}

// parseLoop reads `loop`, `loop cancel <id>` or `loop <every> …`.
func parseLoop(args []string) (Request, error) {
	if len(args) == 0 {
		return Request{Op: OpLoops}, nil
	}
	if args[0] == "cancel" {
		if len(args) != 2 {
			return Request{}, errors.New("loop cancel takes a loop id")
		}
		id, err := strconv.ParseUint(args[1], 10, 64)
		if err != nil || id == 0 {
			return Request{}, fmt.Errorf("loop id must be a positive integer: %q", args[1])
		}
		return Request{Op: OpCancelLoop, Terminal: id}, nil
	}
	every, err := parseEvery(args[0])
	if err != nil {
		return Request{}, err
	}
	req := Request{Op: OpLoop, Every: every}
	if err := parseCommand(args[1:], &req, false); err != nil {
		return Request{}, err
	}
	return req, nil
}

// parseCommand reads the options before a command, --open and --project
// only for run, then the command: the words left, joined by spaces, as ssh
// joins them. Dir is where it runs: --dir's, made absolute, else here, or
// with --project none, for Jun to take the project's.
func parseCommand(args []string, req *Request, run bool) error {
	dir, dirSet := "", false
	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		flag := args[0]
		if flag == "--open" && run && !req.Open {
			req.Open, args = true, args[1:]
			continue
		}
		if flag == "--project" && run && req.Project == "" && len(args) > 1 && strings.TrimSpace(args[1]) != "" {
			req.Project, args = strings.TrimSpace(args[1]), args[2:]
			continue
		}
		if flag == "--dir" && !dirSet && len(args) > 1 && args[1] != "" {
			dir, dirSet, args = args[1], true, args[2:]
			continue
		}
		return fmt.Errorf("unknown, repeated or incomplete option %q", flag)
	}
	req.Command = strings.TrimSpace(strings.Join(args, " "))
	if req.Command == "" {
		return errors.New("no command")
	}
	if req.Project != "" && !dirSet {
		return nil
	}
	abs, err := filepath.Abs(cmp.Or(dir, "."))
	if err != nil {
		return fmt.Errorf("directory: %w", err)
	}
	req.Dir = abs
	return nil
}
