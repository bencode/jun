package tool

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// socketPath is short: a socket's path has a limit that t.TempDir's
// exceed on macOS.
func socketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "jt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return filepath.Join(dir, "jun.sock")
}

// serve starts a Jun that answers as handle does, closed when the test
// ends, and returns its socket's path.
func serve(t *testing.T, handle Handler) string {
	t.Helper()
	path := socketPath(t)
	s, err := Start(path, handle, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return path
}

func run(path string, args ...string) (int, string, string) {
	return runWith(path, "", args...)
}

func runWith(path, stdin string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Main(args, strings.NewReader(stdin), &stdout, &stderr, func(name string) string {
		if name == EnvAPI {
			return path
		}
		return ""
	})
	return code, stdout.String(), stderr.String()
}

func TestTail(t *testing.T) {
	text := "one\ntwo, a long line the terminal wrapped\nthree\n\n  \n"
	if got := Tail(text, 2); got != "two, a long line the terminal wrapped\nthree\n" {
		t.Fatalf("tail 2: %q", got)
	}
	if got := Tail(text, 10); got != "one\ntwo, a long line the terminal wrapped\nthree\n" {
		t.Fatalf("tail 10: %q", got)
	}
	if got := Tail("\n \n", 5); got != "" {
		t.Fatalf("blank: %q", got)
	}
}

func ptr[T any](v T) *T { return &v }
