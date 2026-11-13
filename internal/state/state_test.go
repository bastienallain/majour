package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteThenRead(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if _, found := ReadTime(LastRun); found {
		t.Fatal("found a timestamp before any write")
	}
	want := time.Date(2026, 11, 13, 14, 5, 9, 0, time.UTC)
	if err := WriteTime(LastRun, want); err != nil {
		t.Fatal(err)
	}
	got, found := ReadTime(LastRun)
	if !found || !got.Equal(want) {
		t.Errorf("got %v found=%v, want %v", got, found, want)
	}
}

func TestReadGarbageIsNotFound(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", root)
	dir := filepath.Join(root, "majour")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, LastRun), []byte("not a date"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, found := ReadTime(LastRun); found {
		t.Error("an unreadable timestamp must count as missing")
	}
}
