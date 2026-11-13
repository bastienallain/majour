// Package state remembers when majour last did something, in small files
// under $XDG_STATE_HOME/majour (~/.local/state/majour by default).
package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Names of the timestamps majour keeps.
const (
	LastRun      = "last-run"
	LastReminder = "last-reminder"
)

// Dir is the directory holding the timestamps.
func Dir() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "majour"), nil
}

// ReadTime returns a stored timestamp. found is false when it was never
// written or cannot be read back.
func ReadTime(name string) (t time.Time, found bool) {
	dir, err := Dir()
	if err != nil {
		return time.Time{}, false
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return time.Time{}, false
	}
	t, err = time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	return t, err == nil
}

// WriteTime stores a timestamp.
func WriteTime(name string, t time.Time) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), []byte(t.UTC().Format(time.RFC3339)+"\n"), 0o644)
}
