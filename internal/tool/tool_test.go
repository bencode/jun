package tool

import (
	"bytes"
	"encoding/json"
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

func TestRemoteRefParsingAndTerminalJSON(t *testing.T) {
	req, err := parse([]string{"screen", "air/w1:p1", "--lines", "20"}, strings.NewReader(""))
	if err != nil || req.Op != OpScreen || req.Terminal != 0 || req.Lines != 20 || req.Remote == nil || req.Remote.Machine != "air" || req.Remote.Target != "w1:p1" {
		t.Fatalf("parse remote screen = %+v, %v", req, err)
	}
	req, err = parse([]string{"send", "air/agy-term-web", "hello"}, strings.NewReader(""))
	if err != nil || req.Op != OpSend || req.Terminal != 0 || req.Name != nil || req.Text != "hello" || req.Remote == nil || req.Remote.Machine != "air" || req.Remote.Target != "agy-term-web" {
		t.Fatalf("parse remote send = %+v, %v", req, err)
	}
	req, err = parse([]string{"stop", "air/w1:p1"}, strings.NewReader(""))
	if err != nil || req.Op != OpStop || req.Terminal != 0 || req.Name != nil || req.Remote == nil || req.Remote.Machine != "air" || req.Remote.Target != "w1:p1" {
		t.Fatalf("parse remote stop = %+v, %v", req, err)
	}

	for _, args := range [][]string{
		{"screen", "/w1:p1"},
		{"screen", "air/"},
		{"send", "air/", "hi"},
		{"send", "a b/w1:p1", "hi"},
		{"stop", "air/a\nb"},
	} {
		if _, err := parse(args, strings.NewReader("")); err == nil {
			t.Fatalf("expected parse error for %q, got nil", args)
		}
	}
	if err := CheckName("air/w1:p1"); err == nil {
		t.Fatal("CheckName accepted '/'")
	}

	localJSON, err := json.Marshal(Terminal{ID: 7, Project: "jun", Dir: "/jun", Title: "t", Self: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(localJSON), `"id":7`) || strings.Contains(string(localJSON), `"machine"`) || strings.Contains(string(localJSON), `"pane"`) {
		t.Fatalf("unexpected local Terminal JSON: %s", localJSON)
	}
	remoteJSON, err := json.Marshal(Terminal{Machine: "air", Pane: "w1:p1", Name: "agy-web", Dir: "/web", Title: "web", Agent: "agy", Status: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(remoteJSON), `"id"`) || !strings.Contains(string(remoteJSON), `"machine":"air"`) || !strings.Contains(string(remoteJSON), `"pane":"w1:p1"`) {
		t.Fatalf("unexpected remote Terminal JSON: %s", remoteJSON)
	}
}
