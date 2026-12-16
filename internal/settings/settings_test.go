package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadDefaultsChecksAndExpands(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yaml")
	if s, err := Load(path); err != nil || s.Language != "" || s.Font.Size != 0 {
		t.Fatalf("no file loads as %+v, %v", s, err)
	}
	if s, err := Parse([]byte(Template)); err != nil || s.Theme != "" {
		t.Fatalf("the template loads as %+v, %v", s, err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse([]byte("language: zh\nfont:\n  size: 15\nclaude:\n  configDirs:\n    - ~/.claude\n    - path: /opt/claude/\n      command: reclaude\n"))
	want := []ConfigDir{{Path: filepath.Join(home, ".claude")}, {Path: "/opt/claude", Command: "reclaude"}}
	if err != nil || s.Language != "zh" || s.Font.Size != 15 || !slices.Equal(s.Claude.ConfigDirs, want) {
		t.Fatalf("loaded %+v, %v", s, err)
	}
	for _, bad := range []string{"langauge: zh\n", "language: fr\n", "font:\n  size: 99\n", "claude:\n  configDirs: [rel]\n", "markdown:\n  width: huge\n", "theme: [\n",
		"claude:\n  configDirs:\n    - {path: /opt/claude, comand: reclaude}\n",
		"claude:\n  configDirs:\n    - {command: reclaude}\n",
		"claude:\n  configDirs:\n    - {path: /opt/claude, command: \"a\\nb\"}\n",
		"claude:\n  configDirs:\n    - [/opt/claude]\n"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Fatalf("%q was taken", bad)
		}
	}
}

func TestSetChangesOnlyItsKeyAndKeepsComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jun", "settings.yaml")
	if err := Set(path, []string{"font", "size"}, float32(14)); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(path); err != nil || s.Font.Size != 14 {
		t.Fatalf("a new file loads as %+v, %v", s, err)
	}

	if err := os.WriteFile(path, []byte(Template), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, []string{"language"}, "zh"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), Template) || !strings.HasSuffix(string(data), "language: zh\n") {
		t.Fatalf("setting a commented file wrote %q", data)
	}

	written := "# mine\ntheme: Dracula # dark\nclaude:\n  configDirs:\n    - ~/.claude # default\n"
	if err := os.WriteFile(path, []byte(written), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, []string{"theme"}, "Nord"); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, []string{"font", "size"}, float32(16)); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# mine", "theme: Nord # dark", "- ~/.claude # default", "font:\n  size: 16"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("wrote %q, without %q", data, want)
		}
	}
}

func TestParseRemotes(t *testing.T) {
	s, err := Parse([]byte("remotes:\n  - name: air\n    ssh: newmac\n  - name: mini_1.dev-box\n    ssh: bencode@100.90.76.30\n    socket: /Users/bencode/.config/herdr/herdr.sock\n"))
	if err != nil {
		t.Fatalf("valid remotes failed: %v", err)
	}
	want := []Remote{
		{Name: "air", SSH: "newmac"},
		{Name: "mini_1.dev-box", SSH: "bencode@100.90.76.30", Socket: "/Users/bencode/.config/herdr/herdr.sock"},
	}
	if !slices.Equal(s.Remotes, want) {
		t.Fatalf("got %+v, want %+v", s.Remotes, want)
	}

	for _, bad := range []string{
		"remotes:\n  - name: \"\"\n    ssh: newmac\n",
		"remotes:\n  - name: a/b\n    ssh: newmac\n",
		"remotes:\n  - name: \"a b\"\n    ssh: newmac\n",
		"remotes:\n  - name: a:b\n    ssh: newmac\n",
		"remotes:\n  - name: " + strings.Repeat("a", MaxRemoteName+1) + "\n    ssh: newmac\n",
		"remotes:\n  - name: Local\n    ssh: newmac\n",
		"remotes:\n  - name: air\n    ssh: newmac\n  - name: AIR\n    ssh: other\n",
		"remotes:\n  - name: air\n    ssh: \"\"\n",
		"remotes:\n  - name: air\n    ssh: \"-oProxyCommand=bad\"\n",
		"remotes:\n  - name: air\n    ssh: \" -oBad\"\n",
		"remotes:\n  - name: air\n    ssh: \"a\\nb\"\n",
		"remotes:\n  - name: air\n    ssh: newmac\n    socket: relative/herdr.sock\n",
		"remotes:\n  - name: air\n    ssh: newmac\n    socket: \"~/.config/herdr/herdr.sock\"\n",
		"remotes:\n  - name: air\n    ssh: newmac\n    socket: \"/tmp/a\\nb.sock\"\n",
		"remotes:\n  - name: air\n    ssh: newmac\n    unknown: true\n",
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Fatalf("expected error for %q, got nil", bad)
		}
	}
}
