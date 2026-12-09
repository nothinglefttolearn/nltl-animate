// Package state is what nltl-live saves while playing live, so that after a
// crash the supervisor's restart (`play --resume`) carries on where it was:
// the same scene, held or not, at the same intensity. See docs/live.md,
// "Reliability".
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// State is a show at one moment.
type State struct {
	// Set is the Set file's absolute path: a state from another Set
	// doesn't apply.
	Set string `json:"set"`
	// Scene is the current scene's index in the Set.
	Scene     int     `json:"scene"`
	Hold      bool    `json:"hold"`
	Blackout  bool    `json:"blackout"`
	Intensity float64 `json:"intensity"`
	// BPM is the tempo the clock was keeping: on resume, free time drifts
	// around it until the beat is found again.
	BPM float64 `json:"bpm"`
	// InputUID and InputName are the live input, looked for again on
	// resume even if it isn't there (still unplugged, say).
	InputUID  string    `json:"input_uid,omitempty"`
	InputName string    `json:"input_name,omitempty"`
	Saved     time.Time `json:"saved"`
}

// Path is where the state lives: nltl-live's folder in the user's
// application support (on macOS, ~/Library/Application Support/nltl-live).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "nltl-live", "state.json"), nil
}

// Save writes s to path whole or not at all (a crash mid-write leaves the
// last state), making the folder if needed.
func Save(path string, s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.json")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Load reads the state at path.
func Load(path string) (State, error) {
	var s State
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}
