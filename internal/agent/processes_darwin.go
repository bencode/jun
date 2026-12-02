package agent

import (
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// Foreground returns the agent in the foreground of each of the terminals.
func Foreground(ttys []string) (map[string]Kind, error) {
	if len(ttys) == 0 {
		return map[string]Kind{}, nil
	}
	out, err := ps("-o", "pid=,pgid=,tpgid=,tty=,comm=", "-t", strings.Join(ttys, ","))
	if err != nil {
		return nil, fmt.Errorf("list foreground processes: %w", err)
	}
	return ParseForeground(out), nil
}

// Busy returns the command in the foreground of each of the terminals
// (tty → shell pid) whose shell is not idle.
func Busy(shells map[string]int) (map[string]string, error) {
	if len(shells) == 0 {
		return map[string]string{}, nil
	}
	out, err := ps("-o", "pid=,pgid=,tpgid=,tty=,comm=", "-t", strings.Join(slices.Collect(maps.Keys(shells)), ","))
	if err != nil {
		return nil, fmt.Errorf("list foreground processes: %w", err)
	}
	return ParseBusy(out, shells), nil
}

// TTYs returns the terminal of each running process.
func TTYs(pids []int) (map[int]string, error) {
	result := map[int]string{}
	if len(pids) == 0 {
		return result, nil
	}
	list := make([]string, len(pids))
	for i, pid := range pids {
		list[i] = strconv.Itoa(pid)
	}
	out, err := ps("-o", "pid=,tty=", "-p", strings.Join(list, ","))
	if err != nil {
		return nil, fmt.Errorf("list terminals: %w", err)
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || noTTY(f[1]) {
			continue
		}
		if pid, err := strconv.Atoi(f[0]); err == nil {
			result[pid] = f[1]
		}
	}
	return result, nil
}

// CWDs returns the current directory of each running process.
func CWDs(pids []int) (map[int]string, error) {
	if len(pids) == 0 {
		return map[int]string{}, nil
	}
	list := make([]string, len(pids))
	for i, pid := range pids {
		list[i] = strconv.Itoa(pid)
	}
	out, err := exec.Command("lsof", "-a", "-d", "cwd", "-Fn", "-p", strings.Join(list, ",")).Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil, fmt.Errorf("list current directories: %w", err)
	}
	return ParseCWDs(string(out)), nil
}

// ps runs ps. A silent exit 1 means no match. On macOS an invalid tty
// also exits 1, with a diagnostic instead of the process list.
func ps(args ...string) (string, error) {
	out, err := exec.Command("ps", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		if diagnostic := strings.TrimSpace(string(exit.Stderr)); diagnostic != "" {
			return "", fmt.Errorf("%w: %s", err, diagnostic)
		}
		return string(out), nil
	}
	return string(out), err
}
