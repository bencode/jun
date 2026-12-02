package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPSExitOne(t *testing.T) {
	const diagnostic = "ps: /dev/ttys258: No such file or directory"
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$3" = -t ]; then
    printf '%s\n' '` + diagnostic + `' >&2
fi
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "ps"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	t.Run("vanished tty fails the foreground query", func(t *testing.T) {
		got, err := Foreground([]string{"ttys256", "ttys258"})
		if got != nil || err == nil || !strings.Contains(err.Error(), diagnostic) {
			t.Fatalf("Foreground = %v, %v; want no sample and the ps diagnostic", got, err)
		}
	})
	t.Run("silent exit means no matching PID", func(t *testing.T) {
		got, err := TTYs([]int{12345})
		if err != nil || len(got) != 0 {
			t.Fatalf("TTYs = %v, %v; want no matches and no error", got, err)
		}
	})
}
