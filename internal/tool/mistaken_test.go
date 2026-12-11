package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMistakenCommand(t *testing.T) {
	wd := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"open", "file:/x/a.md"}, `"$JUN_BIN" tool open file:/x/a.md`},
		{[]string{"open", "terminal:7"}, `"$JUN_BIN" tool open terminal:7`},
		{[]string{"open", "terminal:7", "--peek"}, `"$JUN_BIN" tool open terminal:7 --peek`},
		{[]string{"open", "diff:7", "--in", "Review"}, `"$JUN_BIN" tool open diff:7 --in Review`},
		{[]string{"open", "project:jun"}, `"$JUN_BIN" tool open project:jun`},
		{[]string{"open", "perspective:Work"}, `"$JUN_BIN" tool open perspective:Work`},
		{[]string{"send", "7", "run the tests, don't stop"}, `tool send 7 'run the tests, don'\''t stop'`},
	} {
		if got := MistakenCommand(tc.args, wd); !strings.Contains(got, tc.want) {
			t.Errorf("MistakenCommand(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
	for _, args := range [][]string{
		{"open"},
		{"open", "--peek", "/x/a.md"},
		{"open", "--in", "Review", "diff:7"},
		{"open", "file:"},
		{"open", "file:/x/a.md", "/x/b.md"},
	} {
		got := MistakenCommand(args, wd)
		if !strings.Contains(got, `"$JUN_BIN" tool open <target>`) || !strings.Contains(got, "file:<path>") {
			t.Errorf("MistakenCommand(%q) = %q, want valid open usage hint", args, got)
		}
	}
	for _, args := range [][]string{
		nil,
		{"."},
		{"/x/a.md"},
		{"-psn_0_1"},
		{"open", "/x/a.svg"},
		{"open", "notes.md", "other.png"},
		{"open", "."},
	} {
		if got := MistakenCommand(args, wd); got != "" {
			t.Errorf("MistakenCommand(%q) = %q, want none", args, got)
		}
	}
	if err := os.Mkdir(filepath.Join(wd, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := MistakenCommand([]string{"run"}, wd); got != "" {
		t.Errorf("a directory named run is mistaken: %q", got)
	}
	if err := os.Mkdir(filepath.Join(wd, "open"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := MistakenCommand([]string{"open", "file:/x/a.md"}, wd); got != "" {
		t.Errorf("with a directory named open, MistakenCommand = %q, want none", got)
	}
}

func TestOpenPathArgs(t *testing.T) {
	wd := t.TempDir()
	paths, ok := OpenPathArgs([]string{"open", "/x/a.svg", "notes.md"}, wd)
	if !ok || len(paths) != 2 || paths[0] != "/x/a.svg" || paths[1] != "notes.md" {
		t.Fatalf("OpenPathArgs local paths = (%q, %v), want ([\"/x/a.svg\" \"notes.md\"], true)", paths, ok)
	}
	for _, args := range [][]string{
		nil,
		{"open"},
		{"notes.md"},
		{"open", "file:/x/a.md"},
		{"open", "terminal:7"},
		{"open", "diff:7"},
		{"open", "project:jun"},
		{"open", "perspective:Work"},
		{"open", "--peek", "/x/a.md"},
		{"open", "/x/a.md", "file:/x/b.md"},
	} {
		if got, ok := OpenPathArgs(args, wd); ok {
			t.Errorf("OpenPathArgs(%q) = (%q, true), want false", args, got)
		}
	}
	if err := os.Mkdir(filepath.Join(wd, "open"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := OpenPathArgs([]string{"open", "notes.md"}, wd); ok {
		t.Errorf("with ./open dir, OpenPathArgs = (%q, true), want false", got)
	}
}
