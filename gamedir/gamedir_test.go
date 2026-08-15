package gamedir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempGame(t *testing.T) *Dir {
	t.Helper()

	root := t.TempDir()
	for _, sub := range []string{"maps", "scripts", "textures"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte("; test\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/tuning.lisp")
	write("scripts/behavior.lisp")

	d, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestResolveStaysInsideTheGameDirectory(t *testing.T) {
	d := tempGame(t)

	if _, err := d.Map("jrbase1.map"); err != nil {
		t.Errorf("plain name rejected: %v", err)
	}
	if _, err := d.Map("episode1/start.map"); err != nil {
		t.Errorf("subdirectory rejected: %v", err)
	}

	for _, bad := range []string{
		"../../../etc/passwd",
		"../maps/other.map",
		"/etc/passwd",
	} {
		if _, err := d.Map(bad); err == nil {
			t.Errorf("%q was accepted; it escapes the game directory", bad)
		}
	}
}

// A game dir named on the command line can be relative, but nothing downstream
// should depend on the process's working directory staying put.
func TestOpenResolvesToAbsolute(t *testing.T) {
	d := tempGame(t)
	if !filepath.IsAbs(d.Root()) {
		t.Errorf("Root() = %q, want an absolute path", d.Root())
	}
}

func TestBootScriptsSkipMissingAndKeepOrder(t *testing.T) {
	d := tempGame(t) // has tuning + behavior, no scene

	got := d.BootScripts()
	if len(got) != 2 {
		t.Fatalf("got %d boot scripts, want 2: %v", len(got), got)
	}
	if !strings.HasSuffix(got[0], "tuning.lisp") {
		t.Errorf("first boot script is %q, want tuning.lisp — constants must land first", got[0])
	}
	if !strings.HasSuffix(got[1], "behavior.lisp") {
		t.Errorf("second boot script is %q, want behavior.lisp", got[1])
	}
}

func TestOpenRejectsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(f); err == nil {
		t.Error("Open accepted a regular file")
	}
}
