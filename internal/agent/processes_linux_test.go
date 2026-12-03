package agent

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestParseStat(t *testing.T) {
	got, err := parseStat("4242 (a (b) c) S 4000 4242 4000 34819 4300 4194304 0 0")
	want := stat{comm: "a (b) c", pgrp: 4242, tpgid: 4300, tty: 34819}
	if err != nil || got != want {
		t.Fatalf("parseStat = %+v, %v; want %+v", got, err, want)
	}
	for _, s := range []string{"", "1 (x", "1 (x) S 0 1 1"} {
		if _, err := parseStat(s); err == nil {
			t.Errorf("parseStat(%q) succeeded", s)
		}
	}
}

func TestVanishedTTYFails(t *testing.T) {
	if got, err := Foreground([]string{"pts/999999"}); got != nil || err == nil {
		t.Fatalf("Foreground = %v, %v; want no sample and an error", got, err)
	}
}

func TestCWDsOfSelf(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	got, err := CWDs([]int{os.Getpid(), 1 << 30})
	if err != nil || got[os.Getpid()] != wd || len(got) != 1 {
		t.Fatalf("CWDs = %v, %v; want only %s", got, err, wd)
	}
}

// TestForegroundOnPTY runs a program started as claude in the foreground
// of a pseudo-terminal, as an agent runs in Jun's terminals.
func TestForegroundOnPTY(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script(1) is not installed")
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep is not installed")
	}
	dir := t.TempDir()
	claude := dir + "/claude"
	if err := os.Symlink(sleep, claude); err != nil {
		t.Fatal(err)
	}
	ttyFile := dir + "/tty"
	cmd := exec.Command(script, "-qfec", "tty > "+ttyFile+"; exec "+claude+" 30", "/dev/null")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var tty string
	waitUntil(t, func() bool {
		b, _ := os.ReadFile(ttyFile)
		tty = strings.TrimPrefix(strings.TrimSpace(string(b)), "/dev/")
		return tty != ""
	})
	waitUntil(t, func() bool {
		got, err := Foreground([]string{tty})
		return err == nil && got[tty] == Claude
	})
	busy, err := Busy(map[string]int{tty: -1})
	if err != nil || busy[tty] != "claude" {
		t.Fatalf("Busy = %v, %v; want claude on %s", busy, err, tty)
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
