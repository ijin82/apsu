package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadHistory(t *testing.T) {
	dir := t.TempDir()
	logger, err := NewSyncLogger(filepath.Join(dir, "sync_history.log"))
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	for i := 0; i < 3; i++ {
		logger.StartSession("Phone")
		logger.Log("Music", "CREATE FILE", "file.txt", "5 bytes")
		if err := logger.EndSession("SUCCESS", "done"); err != nil {
			t.Fatalf("EndSession() failed: %v", err)
		}
	}

	sessions, err := ReadHistory(filepath.Join(dir, "sync_history.log"), 2)
	if err != nil {
		t.Fatalf("ReadHistory() failed: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("ReadHistory() returned %d sessions, want 2", len(sessions))
	}
	for _, session := range sessions {
		if session.Header == "" || session.Status != "SUCCESS" || session.Summary != "done" {
			t.Fatalf("unexpected session: %+v", session)
		}
		if len(session.Lines) != 1 || !strings.Contains(session.Lines[0], "CREATE FILE") {
			t.Fatalf("unexpected lines: %+v", session.Lines)
		}
	}

	empty, err := ReadHistory(filepath.Join(dir, "missing.log"), 5)
	if err != nil || len(empty) != 0 {
		t.Fatalf("missing history = %#v, err=%v", empty, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "empty.log"), nil, 0600); err != nil {
		t.Fatalf("failed to write empty log: %v", err)
	}
	empty, err = ReadHistory(filepath.Join(dir, "empty.log"), 5)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty history = %#v, err=%v", empty, err)
	}
}

func TestClearHistory(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "sync_history.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "file.txt", "5 bytes")
	if err := logger.EndSession("SUCCESS", "done"); err != nil {
		t.Fatalf("EndSession() failed: %v", err)
	}

	if err := ClearHistory(logPath); err != nil {
		t.Fatalf("ClearHistory() failed: %v", err)
	}
	sessions, err := ReadHistory(logPath, 5)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("history after clear = %#v, err=%v", sessions, err)
	}
	if err := ClearHistory(logPath); err != nil {
		t.Fatalf("ClearHistory() on empty log failed: %v", err)
	}
	if err := ClearHistory(filepath.Join(dir, "missing.log")); err != nil {
		t.Fatalf("ClearHistory() on missing log failed: %v", err)
	}
	if err := ClearHistory(""); err == nil {
		t.Fatal("ClearHistory() accepted an empty path")
	}
}
