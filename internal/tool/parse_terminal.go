package tool

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// parseUpdateTerminal reads what follows `terminals`: update, an id, then
// the options in any order, each once: --name, a timer's --every, --at and
// --text, or --no-timer, and --lead or --no-lead.
func parseUpdateTerminal(args []string) (Request, error) {
	const usage = "terminals takes update <id> [--name <name>] [--every <every>] [--at <HH:MM>] [--text <text>] [--no-timer] " +
		"[--lead <id> | --no-lead], or nothing to list them"
	if len(args) < 3 || args[0] != "update" {
		return Request{}, errors.New(usage)
	}
	id, err := terminalID(args[1])
	if err != nil {
		return Request{}, err
	}
	req, text := Request{Op: OpUpdateTerminal, Terminal: id}, ""
	options := map[string]func(string) error{
		"--name": func(name string) error {
			name = strings.TrimSpace(name)
			req.Name = &name
			return CheckName(name)
		},
		"--every": func(every string) (err error) {
			req.Every, err = parseEvery(every)
			return err
		},
		"--at": func(clock string) (err error) {
			req.At, err = nextAt(time.Now(), clock)
			return err
		},
		"--text": func(t string) error {
			text = t
			return CheckTimerText(t)
		},
		"--lead": func(lead string) (err error) {
			req.Lead, err = terminalID(lead)
			return err
		},
	}
	flags := map[string]*bool{"--no-timer": &req.NoTimer, "--no-lead": &req.NoLead}
	for rest := args[2:]; len(rest) > 0; {
		if flag := flags[rest[0]]; flag != nil && !*flag {
			*flag, rest = true, rest[1:]
			continue
		}
		option := options[rest[0]]
		if option == nil || len(rest) < 2 {
			return Request{}, fmt.Errorf("unknown, repeated or incomplete option %q: %s", rest[0], usage)
		}
		if err := option(rest[1]); err != nil {
			return Request{}, err
		}
		delete(options, rest[0])
		rest = rest[2:]
	}
	timer := req.Every != 0 || !req.At.IsZero()
	if _, textLeft := options["--text"]; !textLeft && !timer {
		return Request{}, errors.New("--text goes with --every or --at")
	}
	if req.NoTimer && timer {
		return Request{}, errors.New("--no-timer goes with no --every or --at")
	}
	if req.NoLead && req.Lead != 0 {
		return Request{}, errors.New("--no-lead goes with no --lead")
	}
	req.Text = text
	return req, nil
}

// parseRoles reads what follows `roles`: nothing, --mine, --open,
// --team and a role's name, or a role's name and --limit.
func parseRoles(args []string) (Request, error) {
	const usage = "roles takes nothing, --mine, --open, --team <name>, or a role's name and --limit <n>"
	if len(args) == 0 {
		return Request{Op: OpRoles}, nil
	}
	if len(args) == 1 && args[0] == "--mine" {
		return Request{Op: OpRoles, Mine: true, Limit: DefaultRoleSessions}, nil
	}
	if len(args) == 1 && args[0] == "--open" {
		return Request{Op: OpRoles, Away: true}, nil
	}
	if args[0] == "--team" {
		if len(args) != 2 {
			return Request{}, errors.New(usage)
		}
		name, err := roleName(args[1], usage)
		return Request{Op: OpRoles, Team: &name}, err
	}
	name, err := roleName(args[0], usage)
	if err != nil {
		return Request{}, err
	}
	req := Request{Op: OpRoles, Name: &name, Limit: DefaultRoleSessions}
	if len(args) == 1 {
		return req, nil
	}
	if len(args) != 3 || args[1] != "--limit" {
		return Request{}, errors.New(usage)
	}
	limit, err := strconv.Atoi(args[2])
	if err != nil || limit < 1 {
		return Request{}, fmt.Errorf("limit must be a positive integer: %q", args[2])
	}
	req.Limit = limit
	return req, nil
}

// roleName is the argument as a role's name, one a terminal can take.
func roleName(arg, usage string) (string, error) {
	name := strings.TrimSpace(arg)
	if err := CheckName(name); err != nil || name == "" {
		return "", errors.New(usage)
	}
	return name, nil
}

// CheckTimerText tells whether a timer can signal with the text: one line
// of at most MaxTimerText bytes.
func CheckTimerText(text string) error {
	if strings.ContainsFunc(text, unicode.IsControl) || len(text) > MaxTimerText {
		return fmt.Errorf("timer text must be one line of at most %d bytes", MaxTimerText)
	}
	return nil
}

// nextAt is the first time after now that the clock, HH:MM, reads so:
// today, or tomorrow once past.
func nextAt(now time.Time, clock string) (time.Time, error) {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return time.Time{}, fmt.Errorf("--at takes a time of day as HH:MM: %q", clock)
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at, nil
}

// CheckName tells whether a terminal can be named so, trimmed: a line of
// at most MaxName bytes that is not a number, as ids are; none drops a
// name.
func CheckName(name string) error {
	if name != strings.TrimSpace(name) || strings.ContainsFunc(name, unicode.IsControl) || len(name) > MaxName {
		return fmt.Errorf("name must be one line of at most %d bytes, trimmed: %q", MaxName, name)
	}
	if _, err := strconv.ParseUint(name, 10, 64); err == nil {
		return fmt.Errorf("name must not be a number, which ids are: %q", name)
	}
	if strings.Contains(name, "/") {
		return fmt.Errorf("name must not contain '/': %q", name)
	}
	return nil
}
