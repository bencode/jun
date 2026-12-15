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
		{[]string{"open", "role:欧拉"}, `"$JUN_BIN" tool open 'role:欧拉'`},
		{[]string{"open", "peek"}, `"$JUN_BIN" tool open peek`},
	} {
		if got := MistakenCommand(tc.args, wd); !strings.Contains(got, tc.want) {
			t.Errorf("MistakenCommand(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
	if got := MistakenCommand([]string{"send", "7", "run the tests, don't stop"}, wd); !strings.Contains(got, `tool send 7 'run the tests, don'\''t stop'`) {
		t.Errorf("jun send with spaces gave %q", got)
	}
	for _, args := range [][]string{nil, {"."}, {"/x/a.md"}, {"-psn_0_1"}, {"open", "/x/a.svg"}} {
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
}
