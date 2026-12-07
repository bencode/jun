package agent

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// ParseForeground reads `ps -o pid=,pgid=,tpgid=,tty=,comm=` output and
// returns the agent leading each terminal's foreground process group.
func ParseForeground(output string) map[string]Kind {
	agents := map[string]Kind{}
	for tty, l := range parseLeaders(output) {
		agents[tty] = l.kind
	}
	return agents
}

// agentProcess is an agent's process.
type agentProcess struct {
	pid  int
	kind Kind
}

// parseLeaders reads `ps -o pid=,pgid=,tpgid=,tty=,comm=` output and
// returns the agent's process leading each terminal's foreground process
// group.
func parseLeaders(output string) map[string]agentProcess {
	agents := map[string]agentProcess{}
	for _, line := range strings.Split(output, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != f[2] || noTTY(f[3]) {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if kind, ok := KindOf(strings.Join(f[4:], " ")); ok && err == nil {
			agents[f[3]] = agentProcess{pid, kind}
		}
	}
	return agents
}

// leaderIn is the process of the agent of the kind leading the
// terminal's foreground process group, in `ps -o pid=,pgid=,tpgid=,tty=,comm=`
// output.
func leaderIn(output, tty string, kind Kind) (int, error) {
	if l, ok := parseLeaders(output)[tty]; ok && l.kind == kind {
		return l.pid, nil
	}
	return 0, fmt.Errorf("no %s leads the foreground of %s", kind, tty)
}

// ParseBusy reads `ps -o pid=,pgid=,tpgid=,tty=,comm=` output and returns
// the command leading each terminal's foreground process group, for the
// terminals (tty → shell pid) where that is not their shell.
func ParseBusy(output string, shells map[string]int) map[string]string {
	busy := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != f[2] {
			continue
		}
		shell, ok := shells[f[3]]
		if pid, err := strconv.Atoi(f[0]); ok && err == nil && pid != shell {
			busy[f[3]] = filepath.Base(strings.Join(f[4:], " "))
		}
	}
	return busy
}

// ParseCWDs reads `lsof -a -d cwd -Fn -p …` output: a p line with each
// process's ID, then an n line with its directory.
func ParseCWDs(output string) map[int]string {
	result := map[int]string{}
	pid := 0
	for _, line := range strings.Split(output, "\n") {
		if rest, ok := strings.CutPrefix(line, "p"); ok {
			pid, _ = strconv.Atoi(rest)
		} else if dir, ok := strings.CutPrefix(line, "n"); ok && pid > 0 && filepath.IsAbs(dir) {
			result[pid] = dir
		}
	}
	return result
}

// noTTY reports whether ps shows that a process has no terminal: ?? on
// macOS, ? elsewhere.
func noTTY(tty string) bool { return tty == "??" || tty == "?" }
