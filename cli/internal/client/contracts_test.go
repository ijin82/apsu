package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type syncSessionFixture struct {
	ID     string      `json:"id"`
	Status string      `json:"status"`
	Events []SyncEvent `json:"events"`
}

func TestContractFixturesMatchClientShapes(t *testing.T) {
	contractDir := filepath.Join("..", "..", "..", "testdata", "contracts")

	infoData, err := os.ReadFile(filepath.Join(contractDir, "api_info.json"))
	if err != nil {
		t.Fatalf("failed to read api_info fixture: %v", err)
	}
	var info ServerInfo
	if err := json.Unmarshal(infoData, &info); err != nil {
		t.Fatalf("api_info fixture does not match ServerInfo: %v", err)
	}
	if info.Name != "Test Phone" || info.TLSPort != 8485 || info.CertFingerprint != "FINGERPRINT" ||
		len(info.Folders) != 1 || !info.Folders[0].IsSync {
		t.Fatalf("api_info fixture = %+v", info)
	}

	sessionData, err := os.ReadFile(filepath.Join(contractDir, "sync_session_active.json"))
	if err != nil {
		t.Fatalf("failed to read session fixture: %v", err)
	}
	var session syncSessionFixture
	if err := json.Unmarshal(sessionData, &session); err != nil {
		t.Fatalf("session fixture does not match client event shape: %v", err)
	}
	if session.Status != "active" || len(session.Events) != 1 || session.Events[0].Kind != "file_create" {
		t.Fatalf("session fixture = %+v", session)
	}
}
