package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nltl-live", "state.json")
	want := State{Set: "/sets/gig.yaml", Scene: 3, Hold: true, Intensity: 1.2, BPM: 132.5, Saved: time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC)}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	// Saving again replaces it, leaving no temporary files behind.
	want.Scene = 4
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load(path); got.Scene != 4 {
		t.Errorf("not replaced: %+v", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("%d files in the folder", len(entries))
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "none.json")); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil {
		t.Error("no error for a broken file")
	}
	// A folder where the file should go.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "state.json"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := Save(filepath.Join(dir, "state.json"), State{}); err == nil {
		t.Error("saved over a folder")
	}
	file := filepath.Join(dir, "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(filepath.Join(file, "x", "state.json"), State{}); err == nil {
		t.Error("saved under a folder that can't be made")
	}
}

func TestPath(t *testing.T) {
	p, err := Path()
	if err != nil {
		t.Skip(err)
	}
	if !strings.HasSuffix(p, filepath.Join("nltl-live", "state.json")) {
		t.Errorf("path %s", p)
	}
}
