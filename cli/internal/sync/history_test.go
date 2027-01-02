package sync

import (
	"encoding/json"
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
		if session.StatusCode != "completed" {
			t.Fatalf("StatusCode = %q, want completed", session.StatusCode)
		}
		if len(session.Lines) != 1 || !strings.Contains(session.Lines[0], "CREATE FILE") {
			t.Fatalf("unexpected lines: %+v", session.Lines)
		}
		if len(session.Events) != 1 || session.Events[0].Kind != "file_create" ||
			session.Events[0].Path != "file.txt" || session.Events[0].Details != "5 bytes" {
			t.Fatalf("unexpected events: %+v", session.Events)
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

func TestDesktopHistoryContractFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "contracts", "desktop_sync_history.json"))
	if err != nil {
		t.Fatalf("failed to read desktop history fixture: %v", err)
	}
	var sessions []HistorySession
	if err := json.Unmarshal(data, &sessions); err != nil {
		t.Fatalf("desktop history fixture does not match []HistorySession: %v", err)
	}
	if len(sessions) != 1 || sessions[0].StatusCode != "completed" || len(sessions[0].Events) != 1 ||
		sessions[0].Events[0].Kind != "file_create" {
		t.Fatalf("desktop history fixture = %+v", sessions)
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
