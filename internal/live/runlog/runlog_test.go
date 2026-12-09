package runlog

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 9, 21, 47, 3, 0, time.UTC)

func TestLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Logs", "nltl-live")
	l, err := Open(dir, func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(l.Path()) != "nltl-live-2026-12-09.log" {
		t.Errorf("path %s", l.Path())
	}
	l.Line("0:42.1  locked   132.0 BPM")
	l.Crash("index out of range", []byte("goroutine 1 [running]:\nmain.main()"), map[string]any{"scene": "cutouts", "bar": 51.3})
	l.Crash(errors.New("x"), nil, math.NaN()) // a state that won't encode
	_, _ = l.Write([]byte("panic: raw from the player\n"))
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	// The same day appends.
	l, _ = Open(dir, func() time.Time { return t0.Add(time.Hour) })
	l.Line("second run")
	_ = l.Close()

	data, err := os.ReadFile(filepath.Join(dir, "nltl-live-2026-12-09.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"2026-12-09 21:47:03  0:42.1  locked   132.0 BPM\n",
		"CRASH: index out of range", `"scene": "cutouts"`, "main.main()",
		"(no state:", "\npanic: raw from the player\n", "2026-12-09 22:47:03  second run",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
}

func TestNilLog(t *testing.T) {
	var l *Log
	l.Line("x")
	l.Crash("x", nil, nil)
	if n, err := l.Write([]byte("abc")); n != 3 || err != nil {
		t.Error("a nil log's Write should take everything")
	}
	if l.Path() != "" || l.Close() != nil {
		t.Error("a nil log should do nothing")
	}
}

func TestOpenErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(file, "logs"), time.Now); err == nil {
		t.Error("opened under a file")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "nltl-live-2026-12-09.log"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, func() time.Time { return t0 }); err == nil {
		t.Error("opened a folder as the log")
	}
	if d, err := Dir(); err == nil && !strings.HasSuffix(d, filepath.Join("Library", "Logs", "nltl-live")) {
		t.Errorf("dir %s", d)
	}
}

func TestFrames(t *testing.T) {
	mem := uint64(800 << 20)
	f := Frames{Memory: func() uint64 { return mem }}
	if f.Summary() != "frames: none drawn" {
		t.Error(f.Summary())
	}
	now := t0
	var lines []string
	frame := func(d time.Duration) {
		now = now.Add(d)
		if line, ok := f.Frame(now); ok {
			lines = append(lines, line)
		}
	}
	frame(0)
	// A slow frame during warm-up doesn't count.
	frame(200 * time.Millisecond)
	for now.Sub(t0) < 50*time.Second {
		frame(time.Second / 60)
	}
	frame(40 * time.Millisecond) // one stutter
	mem = 820 << 20
	for now.Sub(t0) < 130*time.Second {
		frame(time.Second / 60)
	}
	if len(lines) != 2 || !strings.Contains(lines[0], "worst 40 ms, 1 slow (over 33 ms); memory 820 MB") ||
		!strings.Contains(lines[1], "worst 17 ms, 0 slow") {
		t.Errorf("lines %q", lines)
	}
	if s := f.Summary(); !strings.Contains(s, "2m10s, 1 slow after warm-up, worst 40 ms; memory 800 MB at the start, 820 MB at the end") {
		t.Errorf("summary %q", s)
	}
	var nomem Frames
	nomem.Frame(t0)
	if !strings.Contains(nomem.Summary(), "memory 0 MB") {
		t.Error(nomem.Summary())
	}
}
