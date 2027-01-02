package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestContractFixturesMatchSyncSessionShapes(t *testing.T) {
	contractDir := filepath.Join("..", "..", "..", "testdata", "contracts")

	sessionData, err := os.ReadFile(filepath.Join(contractDir, "sync_session_active.json"))
	if err != nil {
		t.Fatalf("failed to read session fixture: %v", err)
	}
	var session SyncSession
	if err := json.Unmarshal(sessionData, &session); err != nil {
		t.Fatalf("session fixture does not match SyncSession: %v", err)
	}
	if !isValidSyncStatus(session.Status) {
		t.Fatalf("session fixture has invalid status %q", session.Status)
	}
	if len(session.Events) != 1 || session.Events[0].Kind != "file_create" ||
		session.Events[0].Operation != "CREATE FILE" {
		t.Fatalf("session fixture events = %+v", session.Events)
	}

	historyData, err := os.ReadFile(filepath.Join(contractDir, "sync_history.json"))
	if err != nil {
		t.Fatalf("failed to read history fixture: %v", err)
	}
	var history []SyncSession
	if err := json.Unmarshal(historyData, &history); err != nil {
		t.Fatalf("history fixture does not match []SyncSession: %v", err)
	}
	if len(history) != 2 || history[0].Status != SyncStatusCompleted || history[1].Status != SyncStatusWarning {
		t.Fatalf("history fixture = %+v", history)
	}
}
