package tool

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// peer is who connected, as the system tells: neither can be forged.
func peer(conn *net.UnixConn) (uint32, int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	var cred *unix.Ucred
	var peerErr error
	if err := raw.Control(func(fd uintptr) {
		cred, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return 0, 0, err
	}
	if peerErr != nil {
		return 0, 0, peerErr
	}
	return cred.Uid, int(cred.Pid), nil
}

func parent(pid int) (int, error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	return parseStatParent(string(stat))
}

// parseStatParent reads the parent's ID from /proc/<pid>/stat: the field
// after the state, which follows the command in parentheses. The command
// may hold spaces and parentheses itself, so the fields start after the
// last ')'.
func parseStatParent(stat string) (int, error) {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, fmt.Errorf("bad stat %q", stat)
	}
	f := strings.Fields(stat[i+1:])
	if len(f) < 2 {
		return 0, fmt.Errorf("bad stat %q", stat)
	}
	return strconv.Atoi(f[1])
}
