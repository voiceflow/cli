package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShortPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	in := filepath.Join(home, ".config", "vf", "config.yaml")
	if got, want := ShortPath(in), "~"+string(os.PathSeparator)+filepath.Join(".config", "vf", "config.yaml"); got != want {
		t.Errorf("ShortPath(%q) = %q, want %q", in, got, want)
	}
	if got := ShortPath("/etc/vf.yaml"); got != "/etc/vf.yaml" {
		t.Errorf("a path outside home should be unchanged, got %q", got)
	}
	if got := ShortPath(home + "other/x"); got != home+"other/x" {
		t.Errorf("a sibling of home should be unchanged, got %q", got)
	}
}
