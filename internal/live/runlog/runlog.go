// Package runlog keeps nltl-live's log on disk: what the terminal shows
// (mode changes, scenes, actions, the input), how smoothly the frames come
// and how much memory is in use, and any crash with the show's state at the
// time, so a gig can be looked back on and a crash reproduced at home. On
// macOS it lives in ~/Library/Logs/nltl-live, one file a day.
package runlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Dir is where the logs go: ~/Library/Logs/nltl-live.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "nltl-live"), nil
}

// Log is a log file. Its methods are safe for concurrent use, and do
// nothing on a nil *Log, so a log that couldn't be opened costs nothing
// but its lines.
type Log struct {
	mu   sync.Mutex
	f    *os.File
	now  func() time.Time
	path string
}

// Open appends to the day's log in dir, making dir if needed.
func Open(dir string, now func() time.Time) (*Log, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "nltl-live-"+now().Format("2006-01-02")+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Log{f: f, now: now, path: path}, nil
}

// Path is the file's path ("" for a nil Log).
func (l *Log) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Line writes one line, with the date and time.
func (l *Log) Line(line string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = fmt.Fprintf(l.f, "%s  %s\n", l.now().Format("2006-01-02 15:04:05"), line)
}

// Write adds p as it is: another process's output (the player's stderr,
// with any panic's trace), passed through by the supervisor.
func (l *Log) Write(p []byte) (int, error) {
	if l == nil {
		return len(p), nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.f.Write(p)
}

// Crash writes a crash: what was panicked with, the goroutine's stack, and
// the show's state (anything that encodes as JSON), and makes sure it's on
// disk before the process goes.
func (l *Log) Crash(value any, stack []byte, state any) {
	if l == nil {
		return
	}
	st, err := json.MarshalIndent(state, "  ", "  ")
	if err != nil {
		st = []byte(fmt.Sprintf("(no state: %v)", err))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = fmt.Fprintf(l.f, "%s  CRASH: %v\n  state: %s\n  stack:\n%s\n",
		l.now().Format("2006-01-02 15:04:05"), value, st, stack)
	_ = l.f.Sync()
}

// Close closes the file.
func (l *Log) Close() error {
	if l == nil {
		return nil
	}
	return l.f.Close()
}
