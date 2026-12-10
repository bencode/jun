package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDetectStatus(t *testing.T) {
	cases := []struct {
		name   string
		kind   Kind
		title  string
		screen string
		want   Status
	}{
		{"claude braille spinner", Claude, "⠐ add-basic-validation-checks", fixture(t, "working.txt"), Working},
		{"claude two-frame spinner", Claude, "◐ 沙箱技术深度调研", "", Working},
		{"claude idle prompt", Claude, "✳ refactor-parser-module", fixture(t, "idle.txt"), Idle},
		{"claude permission dialog", Claude, "✳ some-task", fixture(t, "waiting.txt"), Waiting},
		{"claude numbered prose without cursor", Claude, "✳ fix", "Do you want to:\n1. Log in\n2. Hold\n───\n❯\n───", Idle},
		{"claude dialog without idle title", Claude, "project", fixture(t, "waiting.txt"), Idle},
		{"claude notice waiting for a key", Claude, "Claude Code", "Nothing breaks.\n\n  Enter to continue · Esc to cancel\n\n", Waiting},
		{"claude trust dialog before its title", Claude, "claude", fixture(t, "trust.txt"), Waiting},
		{"claude notice dismissed", Claude, "Claude Code", "  Enter to continue · Esc to cancel\n───\n❯\n───", Idle},
		{"codex action required title", Codex, "[ . ] Action Required | yimi", "", Waiting},
		{"codex selection control", Codex, "⠹ yimi", fixture(t, "codex-waiting.txt"), Waiting},
		{"codex answered question", Codex, "yimi", "• Questions 1/1 answered\n\n› Explain this codebase", Idle},
		{"codex footer alone", Codex, "yimi", "enter to submit answer", Idle},
		{"codex spinner", Codex, "⠹ cc-mission-control", "", Working},
		{"pi working loader", Pi, "π - project", " ⠹ Working (esc to interrupt)\n───\n\n───", Working},
		{"pi ignores claude signals", Pi, "◐ custom", "❯ 1. Example", Idle},
		{"pi loader scrolled out of the tail", Pi, "π - project", "⠹ Working\n" + strings.Repeat("completed\n", 31), Idle},
		{"agy working footer and spinner", Agy, "agy", fixture(t, "agy-working.txt"), Working},
		{"agy working inline cancel hint", Agy, "agy", "Running tool (Enter/Esc to cancel)\n───\n>\n───", Working},
		{"agy working custom title spinner", Agy, "⠹ jun", "", Working},
		{"agy idle prompt", Agy, "agy", fixture(t, "agy-idle.txt"), Idle},
		{"agy waiting command confirmation", Agy, "agy", fixture(t, "agy-waiting-confirm.txt"), Waiting},
		{"agy waiting trust dialog", Agy, "agy", "Trust this folder?\n> 1. Yes, proceed\n  2. No, deny", Waiting},
		{"agy waiting ask_question", Agy, "agy", fixture(t, "agy-waiting-question.txt"), Waiting},
		{"agy waiting beats working spinner mid-turn", Agy, "⠹ jun", fixture(t, "agy-waiting-confirm.txt"), Waiting},
		{"agy waiting framed confirm beats working footer", Agy, "agy", "───\nRun this command?\n> 1. Yes, allow\n  2. No, deny\n───\nesc to cancel", Waiting},
		{"agy working ignores resolved confirm in scrollback", Agy, "agy", fixture(t, "agy-waiting-confirm.txt") + "\n" + fixture(t, "agy-working.txt"), Working},
		{"agy idle ignores markdown quote in scrollback", Agy, "agy", "Do you want to proceed?\n> 1. Yes, allow\n───\n>\n───\n? for shortcuts", Idle},
		{"agy idle ignores spinner and cancel prose in scrollback", Agy, "agy", "⠹ Working\nesc to cancel\n───\n>\n───\n? for shortcuts", Idle},
	}
	for _, c := range cases {
		if got := DetectStatus(c.kind, c.title, c.screen); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestDisplayTitle(t *testing.T) {
	for title, want := range map[string]string{
		"✳ Claude Code":                "Claude Code",
		"⠹ cc-mission-control":         "cc-mission-control",
		"◐ 沙箱技术深度调研":                   "沙箱技术深度调研",
		"[ . ] Action Required | yimi": "yimi",
		"π - work":                     "π - work",
	} {
		if got := DisplayTitle(title); got != want {
			t.Errorf("DisplayTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestIsCommandTitle(t *testing.T) {
	for title, want := range map[string]bool{
		"agy --resume 61f997d1-bc0e-46be-9b37-7bfde8edd4f2":   true,
		"claude --resume 4f6e2a10":                            true,
		"pi --session '/Users/me/.pi/agent/sessions/x.jsonl'": true,
		"π - bencode":             true,
		"⠹ π - work":              true,
		"terminal-role-name-lead": false,
		"nabla 合作简报与伽利略进度":        false,
		"claude":                  false,
		"π":                       false,
		"":                        false,
	} {
		if got := IsCommandTitle(title); got != want {
			t.Errorf("IsCommandTitle(%q) = %v, want %v", title, got, want)
		}
	}
}
