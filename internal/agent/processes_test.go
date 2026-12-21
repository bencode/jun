package agent

import (
	"maps"
	"testing"
)

func TestParseForeground(t *testing.T) {
	output := `
69910 69910 69910 ttys002  /Users/me/.local/bin/claude
12847 12847 12847 ttys000  codex
73453 73453 73453 ttys021  pi
24312 24312 24312 ttys139  agy
19843 19843 19843 ttys140  /Users/me/.local/bin/agy
70001 70001 70001 ttys009  -zsh
80002 80001 80001 ttys011  codex
92114 92114 92293 ttys007  -zsh
92293 92293 92293 ttys007  reclaude
92299 92293 92293 ttys007  /Users/me/.local/bin/claude
92300 92293 92293 ttys007  /Users/me/.local/bin/reclaude
93001 93001 93001 ttys008  claude
93002 93001 93001 ttys008  codex
94001 94001 94001 ttys012  vim
94002 94002 94001 ttys012  claude
 3001  3001     0 ??       claude
19850 19843 19850 ??       /Users/me/.local/bin/agy
`
	// Started by a launcher (007), leading another agent (008), and in the
	// background (012).
	want := map[string]Kind{"ttys002": Claude, "ttys000": Codex, "ttys021": Pi, "ttys139": Agy, "ttys140": Agy,
		"ttys007": Claude, "ttys008": Claude}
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
