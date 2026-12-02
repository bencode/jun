package tool

import (
	"os"
	"testing"
)

func TestParseStatParent(t *testing.T) {
	for stat, want := range map[string]int{
		"1234 (bash) S 1200 1234 1234 34816 1300 4194304": 1200,
		"77 (a (b) c) R 5 77 77 0 -1 4194560":             5,
	} {
		if got, err := parseStatParent(stat); err != nil || got != want {
			t.Errorf("parseStatParent(%q) = %d, %v; want %d", stat, got, err, want)
		}
	}
	for _, stat := range []string{"", "12 (x", "12 (x) S"} {
		if _, err := parseStatParent(stat); err == nil {
			t.Errorf("parseStatParent(%q) succeeded", stat)
		}
	}
}

func TestParentOfSelf(t *testing.T) {
	if got, err := parent(os.Getpid()); err != nil || got != os.Getppid() {
		t.Errorf("parent(self) = %d, %v; want %d", got, err, os.Getppid())
	}
}
