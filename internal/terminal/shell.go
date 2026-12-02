package terminal

import (
	"os"
	"os/exec"
)

// UserShell is the user's shell: $SHELL, else the system's default, as
// the terminal's own default is.
func UserShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return defaultShell
}

// shellCommand starts the user's login shell, as the terminal does by
// default, after the shell's process writes its ID to report: exec keeps
// the process, so the ID, the terminal and the exit code are the shell's.
// A shell that cannot run is left to the terminal's default, which fails
// to start it, so that the failure shows rather than closing as an exit.
func shellCommand(report string) []string {
	shell := UserShell()
	if _, err := exec.LookPath(shell); err != nil {
		return nil
	}
	return loginShellCommand(report, shell)
}
