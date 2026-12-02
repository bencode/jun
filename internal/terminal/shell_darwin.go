package terminal

const defaultShell = "/bin/zsh"

// loginShellCommand runs shell as a login shell, named -<shell> as login
// does, after its process writes its ID to report.
func loginShellCommand(report, shell string) []string {
	return []string{"/bin/zsh", "-fc", `print -r -- $$ > $1; exec -a "-${2:t}" $2`, "jun-shell", report, shell}
}

// programCommand runs argv after its process writes its ID to report, as
// shellCommand does.
func programCommand(report string, argv []string) []string {
	return append([]string{"/bin/zsh", "-fc", `print -r -- $$ > $1; shift; exec "$@"`, "jun-program", report}, argv...)
}
