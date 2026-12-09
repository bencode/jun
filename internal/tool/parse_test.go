package tool

import (
	"strings"
	"testing"
	"time"
)

func TestMainUsage(t *testing.T) {
	if code, out, _ := run(""); code != 2 || out != "" {
		t.Fatalf("no command: %d %q", code, out)
	}
	if code, out, _ := run("", "help"); code != 0 || !strings.Contains(out, "jun tool screen <id>") {
		t.Fatalf("help without Jun: %d", code)
	}
	for _, args := range [][]string{
		{"help", "me"}, {"terminal"}, {"terminals", "1"}, {"watch", "1"}, {"screen"}, {"screen", "0"}, {"screen", "x"},
		{"screen", "1", "--lines"}, {"screen", "1", "--lines", "0"}, {"screen", "1", "--lines", "501"}, {"screen", "1", "-n", "5"},
		{"open"}, {"open", "7"}, {"open", "terminal:0"}, {"open", "terminal:x"}, {"open", "project: "}, {"open", "note:a"},
		{"open", "peek"}, {"open", "peek:1"}, {"open", "diff:7", "--peek"}, {"open", "file:"}, {"open", "file:a", "--peek"}, {"open", "file:a", "--in", "Review"}, {"close", "file:"}, {"open", "terminal:7", "--in", "Review"},
		{"open", "diff:7", "--in"}, {"open", "diff:7", "--in", "A", "--in", "B"}, {"open", "terminal:7", "--peek", "--peek"},
		{"open", "terminal:7", "extra"}, {"close"}, {"close", "project:Jun"}, {"close", "peek", "1"}, {"back", "1"}, {"forward", "x"},
		{"send"}, {"send", "3"}, {"send", "0", "hi"}, {"send", "3", " \n"}, {"send", "3", "hi", "there"},
		{"send", "3", strings.Repeat("x", MaxText+1)},
		{"message", " \n"}, {"message", "a", "b"}, {"message", "--about", "3", "hi"}, {"message", "--title"},
		{"message", "--help"}, {"message", "--kind", "ask"}, {"message", "--link", "terminal:3"}, {"message", strings.Repeat("x", MaxMessage+1)},
		{"message", "--title", " ", "hi"}, {"message", "--title", "a\nb", "hi"}, {"message", "--title", strings.Repeat("x", MaxTitle+1), "hi"},
		{"message", "--title", "a", "--title", "b", "hi"}, {"message", "--kind", "urgent", "hi"},
		{"message", "--link", "peek", "hi"}, {"message", "--link", "perspective:Review", "hi"}, {"message", "--link", "terminal:0", "hi"},
		{"message", "--link", "role: ", "hi"}, {"open", "role:费曼"}, {"close", "role:费曼"}, {"task", "add", "--goal", "1", "--link", "role:费曼", "x"},
		{"message", "update", "0", "hi"}, {"message", "update", "x", "hi"}, {"message", "update", "3"}, {"message", "update", "3", " \n"},
		{"message", "update", "3", "--kind"}, {"message", "update", "3", "--kind", "urgent"}, {"message", "update", "3", "a", "b"},
		{"message", "update", "3", "--title", "a", "b"}, {"message", "update", "3", "-h"}, {"message", "update", "3", strings.Repeat("x", MaxMessage+1)},
		{"run"}, {"run", "--open"}, {"run", "--dir"}, {"run", "--dir", "", "x"}, {"run", "--open", "--open", "x"}, {"run", "--every", "x"},
		{"loop", "5"}, {"loop", "30s", "x"}, {"loop", "90.5s", "x"}, {"loop", "5m"}, {"loop", "5m", "--open", "x"},
		{"loop", "cancel"}, {"loop", "cancel", "0"}, {"loop", "cancel", "1", "2"},
		{"run", "--project"}, {"run", "--project", " ", "x"}, {"run", "--project", "a", "--project", "b", "x"}, {"loop", "5m", "--project", "a", "x"},
		{"roles", "42"}, {"roles", "a", "b"}, {"roles", "--mine", "x"}, {"roles", "a", "--limit"}, {"roles", "a", "--limit", "0"}, {"roles", "a", "--limit", "x"},
		{"roles", "--open", "x"}, {"roles", "--team"}, {"roles", "--team", "a", "b"}, {"roles", "--team", "42"},
		{"join"}, {"join", "0"}, {"join", "x"}, {"join", "1", "2"}, {"leave", "1"},
		{"message", "--task", "0", "hi"}, {"message", "update", "3", "--task", "x"},
		{"message", "delete", "0"}, {"message", "delete", "x"}, {"message", "delete", "7", "8"},
		{"goal", "0"}, {"goal", "x"}, {"goal", "--all", "--state", "open"}, {"goal", "--state", "later"}, {"goal", "--owner", "a"},
		{"goal", "add"}, {"task", "update"}, {"goal", "add", "x"}, {"goal", "add", "--outcome", "o"}, {"goal", "add", "--outcome", "o", "a", "b"}, {"goal", "add", "--goal", "1", "--outcome", "o", "x"},
		{"goal", "add", "--outcome", "a\nb", "x"}, {"goal", "add", "--outcome", "o", "--link", "terminal:3", "x"}, {"goal", "add", "--outcome", "o", "--parent", "-1", "x"},
		{"goal", "update", "1"}, {"goal", "update", "1", "x"}, {"goal", "update", "1", "--state", "doing"}, {"goal", "update", "1", "--rank", "0"},
		{"goal", "update", "1", "--title", ""}, {"goal", "update", "1", "--title", "a", "--title", "b"}, {"goal", "delete"}, {"goal", "delete", "1", "2"},
		{"task", "add", "x"}, {"task", "add", "--goal", "0", "x"}, {"task", "add", "--goal", "1", "--due", "2026-11-28", "x"},
		{"task", "update", "1", "--state", "open"}, {"task", "update", "1", "--parent", "2"}, {"task", "--goal", "x"}, {"task", "--owner", " "},
		{"task", "--match", "a", "--match", "b"}, {"task", "update", "1", "--priority", "P3"}, {"task", "update", "1", "--priority", "p0"},
		{"task", "update", "1", "--priority", ""}, {"goal", "update", "1", "--priority", "P0"},
		{"terminals", "update"}, {"terminals", "update", "3"}, {"terminals", "update", "3", "达芬奇"}, {"terminals", "update", "0", "--name", "a"},
		{"terminals", "update", "x", "--name", "a"}, {"terminals", "update", "3", "--name", "42"}, {"terminals", "update", "3", "--name", "a\nb"},
		{"terminals", "update", "3", "--name", strings.Repeat("x", MaxName+1)}, {"terminals", "update", "3", "--name", "a", "b"},
		{"terminals", "name", "3", "--name", "a"}, {"terminals", "update", "3", "--name", "a\tb"}, {"terminals", "update", "3", "--name", "a\x1b[2mb"},
		{"terminals", "update", "3", "--every", "30s"}, {"terminals", "update", "3", "--every", "90.5s"}, {"terminals", "update", "3", "--every"},
		{"terminals", "update", "3", "--at", "25:00"}, {"terminals", "update", "3", "--at", "9"}, {"terminals", "update", "3", "--text", "hi"}, {"terminals", "update", "3", "--text", ""},
		{"terminals", "update", "3", "--no-timer", "--every", "5m"}, {"terminals", "update", "3", "--at", "09:00", "--no-timer"},
		{"terminals", "update", "3", "--every", "5m", "--every", "1h"}, {"terminals", "update", "3", "--no-timer", "--no-timer"},
		{"terminals", "update", "3", "--every", "5m", "--text", "a\nb"},
		{"terminals", "update", "3", "--every", "5m", "--text", strings.Repeat("x", MaxTimerText+1)},
		{"terminals", "update", "3", "--lead", "0"}, {"terminals", "update", "3", "--lead", "x"}, {"terminals", "update", "3", "--lead"},
		{"terminals", "update", "3", "--lead", "5", "--no-lead"}, {"terminals", "update", "3", "--no-lead", "--no-lead"},
	} {
		if code, _, stderr := run("/nowhere", args...); code != 2 || !strings.Contains(stderr, usage) {
			t.Errorf("%q: exit %d, %q", args, code, stderr)
		}
	}
	// Standard input beyond the limit is refused, not cut to it.
	if code, _, stderr := runWith("/nowhere", strings.Repeat("x", MaxText)+"\n\n\n", "send", "3", "-"); code != 2 || !strings.Contains(stderr, "at most") {
		t.Errorf("long standard input: exit %d, %q", code, stderr)
	}
	if code, _, stderr := run("", "terminals"); code != 1 || !strings.Contains(stderr, EnvAPI+" is not set") || !strings.Contains(stderr, EnvCommand) {
		t.Fatalf("without JUN_API: %d %q", code, stderr)
	}
	if code, _, stderr := run(socketPath(t), "terminals"); code != 1 || !strings.Contains(stderr, "cannot reach Jun") {
		t.Fatalf("without Jun: %d %q", code, stderr)
	}
}

func TestAtIsTheNextTimeTheClockReadsSo(t *testing.T) {
	now := time.Date(2026, 11, 20, 14, 30, 0, 0, time.Local)
	for clock, want := range map[string]time.Time{
		"15:00": time.Date(2026, 11, 20, 15, 0, 0, 0, time.Local),
		"14:30": time.Date(2026, 11, 21, 14, 30, 0, 0, time.Local), // now is past
		"09:05": time.Date(2026, 11, 21, 9, 5, 0, 0, time.Local),
	} {
		if at, err := nextAt(now, clock); err != nil || !at.Equal(want) {
			t.Errorf("%s: %v %v, want %v", clock, at, err, want)
		}
	}
	// --at goes on its own, or first before --every.
	req, err := parse([]string{"terminals", "update", "3", "--at", "15:00", "--every", "1h"}, nil)
	if err != nil || req.At.IsZero() || !req.At.After(time.Now()) || req.Every != time.Hour {
		t.Fatalf("--at with --every: %+v %v", req, err)
	}
}

// A role is a message's link, by name.
func TestARoleIsALink(t *testing.T) {
	req, err := parse([]string{"message", "--link", "role:费曼", "It waits"}, nil)
	if err != nil || *req.Target != (Target{Kind: TargetRole, Name: "费曼"}) || req.Target.String() != "role:费曼" {
		t.Fatalf("%+v, %v", req, err)
	}
}
