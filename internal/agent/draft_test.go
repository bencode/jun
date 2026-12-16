package agent

import (
	"strings"
	"testing"
)

// The screens follow snapshots of the agents' terminals: a row each,
// separated by "\r\n", styles reset before each run.
func vt(rows ...string) []byte {
	return []byte(strings.Join(rows, "\r\n") + "\x1b[5;3H\x1b[0m")
}

const (
	rule     = "\x1b[0m\x1b[38;2;136;136;136m──────────\x1b[0m"
	piRule   = "\x1b[0m\x1b[38;5;5m──────────\x1b[0m"
	labelled = "\x1b[0m\x1b[38;2;136;136;136m────── fix-parser ─\x1b[0m"
)

func TestHasDraft(t *testing.T) {
	claudeStatus := "  ➜ jun git:(main) | Opus | tokens:0k"
	cases := []struct {
		name   string
		kind   Kind
		screen []byte
		want   bool
	}{
		{"claude empty", Claude, vt("⏺ Done.", "", rule, "❯ ", rule, claudeStatus), false},
		{"claude placeholder", Claude, vt("", rule, "❯ \x1b[0m\x1b[2mTry \"edit app.go to…\"\x1b[0m", rule, claudeStatus), false},
		{"claude light placeholder, gray without dim", Claude, vt("", rule, "❯ \x1b[0m\x1b[38;2;95;95;95mTry \"fix typecheck errors\"\x1b[0m", rule, claudeStatus), false},
		{"claude light suggestion, gray without dim", Claude, vt("", labelled, "❯ \x1b[0m\x1b[38;2;95;95;95mrun the tests\x1b[0m", rule, claudeStatus), false},
		{"claude ansi gray placeholder without dim", Claude, vt("", rule, "❯ \x1b[0m\x1b[90mTry \"fix typecheck errors\"\x1b[0m", rule, claudeStatus), false},
		{"claude 256-color gray placeholder without dim", Claude, vt("", rule, "❯ \x1b[0m\x1b[38;5;242mTry \"fix typecheck errors\"\x1b[0m", rule, claudeStatus), false},
		{"claude colon gray placeholder without dim", Claude, vt("", rule, "❯ \x1b[0m\x1b[38:2::95:95:95mTry \"fix typecheck errors\"\x1b[0m", rule, claudeStatus), false},
		{"claude light shell mode, gray placeholder without dim", Claude, vt("", rule, "\x1b[0m\x1b[38;2;225;0;128m! \x1b[0m\x1b[38;2;95;95;95mTry \"fix typecheck errors\"\x1b[0m", rule, claudeStatus), false},
		{"claude light shell mode draft", Claude, vt("", rule, "\x1b[0m\x1b[38;2;225;0;128m! \x1b[0mls", rule, claudeStatus), true},
		{"claude light shell mode bang draft", Claude, vt("", rule, "\x1b[0m\x1b[38;2;225;0;128m! \x1b[0m!", rule, claudeStatus), true},
		{"claude dark shell mode bang draft", Claude, vt("", rule, "\x1b[0m\x1b[38;2;253;93;177m!\x1b[0m !", rule, claudeStatus), true},
		{"claude pasted draft", Claude, vt("", rule, "❯ [Pasted text #1 +6 lines]", rule, claudeStatus), true},
		{"claude light bare slash draft", Claude, vt("", rule, "❯ \x1b[0m\x1b[38;2;76;76;238m/help\x1b[0m", rule, claudeStatus), true},
		{"claude dark bare slash draft", Claude, vt("", rule, "❯ \x1b[0m\x1b[38;2;177;185;249m/compact\x1b[0m", rule, claudeStatus), true},
		{"claude ansi blue slash draft", Claude, vt("", rule, "❯ \x1b[0m\x1b[34m/help\x1b[0m", rule, claudeStatus), true},
		{"claude light slash draft with args", Claude, vt("", rule, "❯ \x1b[0m\x1b[38;2;76;76;238m/help\x1b[0m foo", rule, claudeStatus), true},
		{"claude suggestion, in 256 colors and dim", Claude, vt("", labelled, "❯ \x1b[0m\x1b[38;5;246;2mrun the tests\x1b[0m", rule, claudeStatus), false},
		{"claude draft", Claude, vt("", rule, "❯ hi draft", rule, claudeStatus), true},
		{"claude draft under a labelled rule", Claude, vt("", labelled, "❯ 可以的，提PR", rule, claudeStatus), true},
		{"claude draft on its second line", Claude, vt("", rule, "❯ ", "  and then", rule, claudeStatus), true},
		{"claude draft in bold", Claude, vt("", rule, "❯ \x1b[0m\x1b[1;2m\x1b[22mhi\x1b[0m", rule, claudeStatus), true},
		{"claude shell mode, empty", Claude, vt("", rule, "\x1b[0m\x1b[38;2;253;93;177m!\x1b[0m ", rule, "\x1b[0m\x1b[2m  ! for shell mode\x1b[0m"), false},
		{"claude shell mode draft", Claude, vt("", rule, "\x1b[0m\x1b[38;2;253;93;177m!\x1b[0m ls", rule), true},
		{"pi draft that starts like a prompt", Pi, vt("", piRule, "!", piRule), true},
		{"claude no input box", Claude, vt("Do you want to proceed?", "❯ 1. Yes", "  2. No"), false},
		{"codex placeholder", Codex, vt("› fix the bug", "", "• Fixed.", "", "\x1b[0m\x1b[1m›\x1b[0m \x1b[0m\x1b[2mAsk Codex to do anything\x1b[0m", "", "  ? for shortcuts"), false},
		{"codex draft", Codex, vt("› fix the bug", "", "• Fixed.", "", "\x1b[0m\x1b[1m›\x1b[0m hi draft", "", "  tab to queue message"), true},
		{"pi empty", Pi, vt("Done.", piRule, "", piRule, "\x1b[0m\x1b[2m~/work/jun (main)\x1b[0m"), false},
		{"pi working, empty", Pi, vt("── ⠦ Working ──", "", piRule, "\x1b[0m\x1b[2m~/work/jun (main)\x1b[0m"), false},
		{"pi draft", Pi, vt("Done.", piRule, "hi draft\x1b[0m\x1b[7m \x1b[0m", piRule, "\x1b[0m\x1b[2m~/work/jun (main)\x1b[0m"), true},
		{"agy empty", Agy, vt("Done.", "", rule, "> ", rule, "? for shortcuts"), false},
		{"agy placeholder", Agy, vt("", rule, "> \x1b[0m\x1b[2mAsk anything...\x1b[0m", rule, "? for shortcuts"), false},
		{"agy draft", Agy, vt("", rule, "> fix the parser", rule, "? for shortcuts"), true},
		{"agy shell mode, empty", Agy, vt("", rule, "! ", rule, "? for shortcuts"), false},
		{"agy shell mode draft", Agy, vt("", rule, "! git status", rule, "? for shortcuts"), true},
		{"agy no input box", Agy, vt("Run this command?", "> 1. Yes, allow", "  2. No, deny"), false},
		// What agy 1.5.25 shows, its hints in a color, the user's text in
		// the terminal's own.
		{"agy placeholder in a color", Agy, []byte(fixture(t, "agy-placeholder.vt")), false},
		{"agy shell mode draft", Agy, []byte(fixture(t, "agy-shell-draft.vt")), true},
		{"agy pasted draft with a file", Agy, []byte(fixture(t, "agy-pasted-draft.vt")), true},
		{"agy placeholder over a background task", Agy, []byte(fixture(t, "agy-tasks-placeholder.vt")), false},
		{"agy draft over a background task", Agy, []byte(fixture(t, "agy-tasks-draft.vt")), true},
		{"strings and colors with colons skipped", Claude, vt("\x1b]8;;https://x\x07link\x1b]8;;\x1b\\", rule, "❯ \x1b[0m\x1b[38:2::1:2:3;2mhint\x1b[0m", rule), false},
	}
	for _, c := range cases {
		if got := HasDraft(c.kind, c.screen); got != c.want {
			t.Errorf("%s: %v, want %v\n%s", c.name, got, c.want, typedText(c.screen, usesMutedHints(c.kind)))
		}
	}
}
