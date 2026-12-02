//go:build !darwin

package terminal

// defaultShell is the one POSIX promises: zsh, and even bash, may be
// missing, as on a minimal Debian or Ubuntu.
const defaultShell = "/bin/sh"

// loginShellCommand runs shell as a login shell after its process writes
// its ID to report. POSIX sh cannot name the program -<shell> (exec -a),
// so the shell is asked with -l, which bash, zsh, fish and dash all take.
func loginShellCommand(report, shell string) []string {
	return []string{"/bin/sh", "-c", `echo $$ > "$1"; exec "$2" -l`, "jun-shell", report, shell}
}

// programCommand runs argv after its process writes its ID to report, as
// shellCommand does.
func programCommand(report string, argv []string) []string {
	return append([]string{"/bin/sh", "-c", `echo $$ > "$1"; shift; exec "$@"`, "jun-program", report}, argv...)
}
