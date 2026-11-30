package agent

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseForeground(t *testing.T) {
	output := `
69910 69910 69910 ttys002  /Users/me/.local/bin/claude
12847 12847 12847 ttys000  codex
73453 73453 73453 ttys021  pi
70001 70001 70001 ttys009  -zsh
80002 80001 80001 ttys011  codex
 3001  3001     0 ??       claude
`
	want := map[string]Kind{"ttys002": Claude, "ttys000": Codex, "ttys021": Pi}
	if got := ParseForeground(output); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseBusy(t *testing.T) {
	output := `
70001 70001 70001 ttys009  -zsh
70100 70001 70300 ttys010  -zsh
70300 70300 70300 ttys010  /usr/local/bin/codex
70301 70300 70300 ttys010  node
70400 70400 70500 ttys011  -zsh
70600 70600 70600 ttys012  sleep
`
	shells := map[string]int{"ttys009": 70001, "ttys010": 70100, "ttys011": 70400}
	// Idle (009), its leader gone (011), and not one of Jun's terminals (012).
	want := map[string]string{"ttys010": "codex"}
	if got := ParseBusy(output, shells); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseCWDs(t *testing.T) {
	output := "p70001\nfcwd\nn/Users/me/work/jun wt\np70002\nfcwd\nn/\np70003\n"
	want := map[int]string{70001: "/Users/me/work/jun wt", 70002: "/"}
	if got := ParseCWDs(output); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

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
