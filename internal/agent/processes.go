package agent

import (
	"cmp"
	"path/filepath"
	"strconv"
	"strings"
)

// ParseForeground reads `ps -o pid=,pgid=,tpgid=,tty=,comm=` output and
// returns the agent in each terminal's foreground process group: its leader,
// or the first one a leader that is no agent runs, as a launcher does.
func ParseForeground(output string) map[string]Kind {
	leaders, members := map[string]Kind{}, map[string]Kind{}
	for _, line := range strings.Split(output, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[1] != f[2] || noTTY(f[3]) {
			continue
		}
		kind, ok := KindOf(strings.Join(f[4:], " "))
		if !ok {
			kind = ""
		}
		if f[0] == f[1] {
			leaders[f[3]] = kind
		} else if _, found := members[f[3]]; ok && !found {
			members[f[3]] = kind
		}
	}
	agents := map[string]Kind{}
	for tty, kind := range leaders {
		if kind = cmp.Or(kind, members[tty]); kind != "" {
			agents[tty] = kind
		}
	}
	return agents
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
