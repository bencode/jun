package tool

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

func parseMessage(args []string, stdin io.Reader) (Request, error) {
	if len(args) == 0 {
		return Request{Op: OpMessages}, nil
	}
	if args[0] == "update" && len(args) > 1 {
		return parseUpdateMessage(args[1:], stdin)
	}
	if args[0] == "delete" && len(args) > 1 {
		id, err := strconv.ParseUint(args[1], 10, 64)
		if err != nil || id == 0 || len(args) > 2 {
			return Request{}, errors.New("message delete takes one id, a positive integer")
		}
		return Request{Op: OpDeleteMessage, Message: id}, nil
	}
	req := Request{Op: OpMessage}
	flags := map[string]func(string) error{
		"--title": func(title string) error {
			if strings.TrimSpace(title) == "" || strings.ContainsAny(title, "\r\n") || len(title) > MaxTitle {
				return fmt.Errorf("title must be one line of 1 to %d bytes", MaxTitle)
			}
			req.Title = title
			return nil
		},
		"--kind": func(kind string) (err error) {
			req.Kind, err = parseKind(kind)
			return err
		},
		"--link": func(resource string) error {
			target, err := parseTarget(resource)
			if err != nil {
				return err
			}
			if target.Kind == TargetPeek || target.Kind == TargetPerspective {
				return errors.New("--link takes terminal:<id>, diff:<id>, role:<name>, file:<path> or project:<name>")
			}
			req.Target = &target
			return nil
		},
		"--task": func(id string) (err error) {
			req.Task, err = itemID("task", id)
			return err
		},
	}
	for len(args) > 1 && flags[args[0]] != nil {
		if err := flags[args[0]](args[1]); err != nil {
			return Request{}, err
		}
		delete(flags, args[0])
		args = args[2:]
	}
	if len(args) == 0 && req.Title != "" {
		return req, nil
	}
	if len(args) != 1 || isFlag(args[0]) {
		return Request{}, errors.New("message takes a text, or - for standard input, after --title <title>, --kind <kind>, --link <resource> and --task <id>, all optional")
	}
	text, err := readText(args[0], stdin, MaxMessage)
	if errors.Is(err, errBlank) && req.Title != "" {
		return req, nil
	}
	if err != nil {
		return Request{}, err
	}
	req.Text = text
	return req, nil
}

// parseUpdateMessage reads what follows `message update`: an id, then a
// kind, a task, a reply or any of them.
func parseUpdateMessage(args []string, stdin io.Reader) (Request, error) {
	const usage = "message update takes an id, then --kind <kind>, --task <id>, a text or - for standard input, at least one"
	id, err := strconv.ParseUint(args[0], 10, 64)
	if err != nil || id == 0 {
		return Request{}, fmt.Errorf("message id must be a positive integer: %q", args[0])
	}
	req, rest := Request{Op: OpUpdateMessage, Message: id}, args[1:]
	for len(rest) > 1 && (rest[0] == "--kind" && req.Kind == "" || rest[0] == "--task" && req.Task == 0) {
		if rest[0] == "--kind" {
			req.Kind, err = parseKind(rest[1])
		} else {
			req.Task, err = itemID("task", rest[1])
		}
		if err != nil {
			return Request{}, err
		}
		rest = rest[2:]
	}
	changed := req.Kind != "" || req.Task != 0
	if len(rest) == 0 && changed {
		return req, nil
	}
	if len(rest) != 1 || isFlag(rest[0]) {
		return Request{}, errors.New(usage)
	}
	text, err := readText(rest[0], stdin, MaxMessage)
	if errors.Is(err, errBlank) && changed {
		return req, nil
	}
	if err != nil {
		return Request{}, err
	}
	req.Text = text
	return req, nil
}

func parseKind(kind string) (MessageKind, error) {
	if !slices.Contains(MessageKinds, MessageKind(kind)) {
		return "", fmt.Errorf("kind must be one of %v, not %q", MessageKinds, kind)
	}
	return MessageKind(kind), nil
}
