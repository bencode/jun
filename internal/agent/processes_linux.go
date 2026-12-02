package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// On Linux the processes are read from /proc, which every system has,
// where ps and lsof may be missing. The lines Foreground and Busy read
// are those `ps -o pid=,pgid=,tpgid=,tty=,comm=` prints, for the parsers
// both systems share.

// Foreground returns the agent in the foreground of each of the terminals.
func Foreground(ttys []string) (map[string]Kind, error) {
	if len(ttys) == 0 {
		return map[string]Kind{}, nil
	}
	out, err := psLines(ttys)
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
	ttys := make([]string, 0, len(shells))
	for tty := range shells {
		ttys = append(ttys, tty)
	}
	out, err := psLines(ttys)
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
	names := ptyNames()
	for _, pid := range pids {
		st, err := readStat(pid)
		if err != nil {
			continue // ended
		}
		if tty, ok := names[st.tty]; ok {
			result[pid] = tty
		}
	}
	return result, nil
}

// CWDs returns the current directory of each running process.
func CWDs(pids []int) (map[int]string, error) {
	result := map[int]string{}
	for _, pid := range pids {
		if dir, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid)); err == nil && filepath.IsAbs(dir) {
			result[pid] = dir
		}
	}
	return result, nil
}

// psLines lists the processes on the terminals as ps does. A terminal
// that is gone fails the query, as it fails ps on macOS: its agent is
// unknown, not absent.
func psLines(ttys []string) (string, error) {
	want := map[uint64]string{}
	for _, tty := range ttys {
		var st syscall.Stat_t
		if err := syscall.Stat("/dev/"+tty, &st); err != nil {
			return "", fmt.Errorf("/dev/%s: %w", tty, err)
		}
		want[st.Rdev] = tty
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		st, err := readStat(pid)
		if err != nil {
			continue
		}
		tty, ok := want[st.tty]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "%d %d %d %s %s\n", pid, st.pgrp, st.tpgid, tty, command(pid, st.comm))
	}
	return b.String(), nil
}

// command is the name ps shows: the program as it was started, its
// argv[0], which a program may have set as its title, else the kernel's
// name of it, cut to 15 bytes.
func command(pid int, comm string) string {
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err == nil {
		argv0, _, _ := strings.Cut(string(cmdline), "\x00")
		if argv0 = strings.TrimSpace(argv0); argv0 != "" {
			return argv0
		}
	}
	return comm
}

type stat struct {
	comm        string
	pgrp, tpgid int
	tty         uint64 // the device number of its terminal; 0 for none
}

func readStat(pid int) (stat, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return stat{}, err
	}
	return parseStat(string(b))
}

// parseStat reads /proc/<pid>/stat: the ID, the command in parentheses,
// which may hold spaces and parentheses itself, then the state, the
// parent, the process group, the session, the terminal and the terminal's
// foreground process group.
func parseStat(s string) (stat, error) {
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return stat{}, errors.New("bad stat")
	}
	f := strings.Fields(s[end+1:])
	if len(f) < 6 {
		return stat{}, errors.New("bad stat")
	}
	pgrp, err1 := strconv.Atoi(f[2])
	tty, err2 := strconv.ParseInt(f[4], 10, 64)
	tpgid, err3 := strconv.Atoi(f[5])
	if err := errors.Join(err1, err2, err3); err != nil {
		return stat{}, fmt.Errorf("bad stat: %w", err)
	}
	return stat{comm: s[open+1 : end], pgrp: pgrp, tpgid: tpgid, tty: uint64(uint32(tty))}, nil
}

// ptyNames names the pseudo-terminals by their device numbers, as pts/3.
func ptyNames() map[uint64]string {
	names := map[uint64]string{}
	entries, _ := os.ReadDir("/dev/pts")
	for _, e := range entries {
		var st syscall.Stat_t
		if _, err := strconv.Atoi(e.Name()); err == nil && syscall.Stat("/dev/pts/"+e.Name(), &st) == nil {
			names[st.Rdev] = "pts/" + e.Name()
		}
	}
	return names
}
