package agent

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// leader is the process of the agent of the kind leading the terminal's
// foreground.
func leader(tty string, kind Kind) (int, error) {
	out, err := ps("-o", "pid=,pgid=,tpgid=,tty=,comm=", "-t", tty)
	if err != nil {
		return 0, fmt.Errorf("list foreground processes: %w", err)
	}
	return leaderIn(out, tty, kind)
}

// environ is the process's environment, as it was started.
func environ(pid int) (map[string]string, error) {
	args, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	return parseProcArgs(args)
}

// parseProcArgs reads what kern.procargs2 gives: the number of arguments,
// the program's path and its padding, the arguments, then the
// environment, each ending with a zero byte.
func parseProcArgs(b []byte) (map[string]string, error) {
	if len(b) < 4 {
		return nil, errors.New("bad procargs2")
	}
	argc := int(binary.LittleEndian.Uint32(b))
	path, rest, _ := strings.Cut(string(b[4:]), "\x00")
	if path == "" {
		return nil, errors.New("bad procargs2")
	}
	words := strings.Split(strings.TrimLeft(rest, "\x00"), "\x00")
	if len(words) < argc {
		return nil, errors.New("bad procargs2")
	}
	return parseEnviron(words[argc:]), nil
}

// startTime is when the process started.
func startTime(pid int) (time.Time, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, err
	}
	start := info.Proc.P_starttime
	if start.Sec == 0 {
		return time.Time{}, fmt.Errorf("no process %d", pid)
	}
	return time.Unix(start.Sec, int64(start.Usec)*1000), nil
}

// openPaths are the files and directories the process keeps open.
func openPaths(pid int) ([]string, error) {
	out, err := exec.Command("lsof", "-p", strconv.Itoa(pid), "-Fn").Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if path, ok := strings.CutPrefix(line, "n"); ok && strings.HasPrefix(path, "/") {
			paths = append(paths, path)
		}
	}
	return paths, nil
}
