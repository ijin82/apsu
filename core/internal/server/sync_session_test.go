package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func stringPtr(value string) *string { return &value }
func intPtr(value int) *int          { return &value }

func TestSyncSessionStoreLifecycle(t *testing.T) {
	store := newSyncSessionStore("")
	started := store.start("session-1", "Phone")
	if started.Status != SyncStatusActive || started.DeviceName != "Phone" || started.FinishedAt != nil {
		t.Fatalf("started session = %+v", started)
	}

	updated, err := store.update(SyncSessionUpdate{
		SessionID:    "session-1",
		Folder:       stringPtr("Music"),
		CurrentItem:  stringPtr("song.mp3"),
		Created:      intPtr(2),
		Updated:      intPtr(1),
		Deleted:      intPtr(3),
		Skipped:      intPtr(1),
		Errors:       intPtr(1),
		TotalOps:     intPtr(10),
		ProcessedOps: intPtr(4),
	})
	if err != nil {
		t.Fatalf("update() failed: %v", err)
	}
	if updated.Folder != "Music" || updated.CurrentItem != "song.mp3" || updated.Created != 2 ||
		updated.Updated != 1 || updated.Deleted != 3 || updated.Skipped != 1 || updated.Errors != 1 ||
		updated.TotalOps != 10 || updated.ProcessedOps != 4 {
		t.Fatalf("updated session = %+v", updated)
	}

	finished, err := store.finish(SyncSessionUpdate{
		SessionID: "session-1",
		Status:    stringPtr(SyncStatusWarning),
		Summary:   stringPtr("1 error"),
		Error:     stringPtr("one file failed"),
	})
	if err != nil {
		t.Fatalf("finish() failed: %v", err)
	}
	if finished.Status != SyncStatusWarning || finished.FinishedAt == nil ||
		finished.Summary != "1 error" || finished.Error != "one file failed" {
		t.Fatalf("finished session = %+v", finished)
	}

	current := store.current()
	if current == nil || current.ID != "session-1" || current.Status != SyncStatusWarning {
		t.Fatalf("current session = %+v", current)
	}

	if _, err := store.update(SyncSessionUpdate{SessionID: "missing"}); err == nil {
		t.Fatal("update() accepted an unknown session")
	}
	if _, err := store.finish(SyncSessionUpdate{SessionID: "missing"}); err == nil {
		t.Fatal("finish() accepted an unknown session")
	}
}

func TestSyncSessionStoreMarkStaleInterrupted(t *testing.T) {
	store := newSyncSessionStore("")
	store.start("session-1", "Phone")
	store.mu.Lock()
	store.sessions["session-1"].UpdatedAt = time.Now().Add(-SyncSessionStaleAfter - time.Second)
	store.mu.Unlock()

	current := store.current()
	if current == nil || current.Status != SyncStatusInterrupted || !strings.Contains(current.Error, "timed out") {
		t.Fatalf("stale session = %+v", current)
	}
}

func TestSyncSessionStoreSupersedesActive(t *testing.T) {
	store := newSyncSessionStore("")
	store.start("session-1", "Phone")
	store.start("session-2", "Phone")
	first := store.sessions["session-1"]
	if first.Status != SyncStatusInterrupted {
		t.Fatalf("first session status = %q, want interrupted", first.Status)
	}
	if current := store.current(); current == nil || current.ID != "session-2" {
		t.Fatalf("current session = %+v", current)
	}
}

func TestSyncSessionEventsHistoryAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync_history.json")
	store := newSyncSessionStore(path)
	store.start("session-1", "Phone")
	store.start("session-2", "Phone")

	eventTime := time.Now().UTC()
	events := []SyncEvent{
		{Timestamp: eventTime, Folder: "Music", Operation: "CREATE FILE", Path: "a.txt", Details: "1 byte"},
		{Timestamp: eventTime, Folder: "Music", Operation: "CREATE DIR", Path: "Sub"},
	}
	if _, err := store.update(SyncSessionUpdate{SessionID: "session-2", Events: events}); err != nil {
		t.Fatalf("update() events failed: %v", err)
	}
	finished, err := store.finish(SyncSessionUpdate{SessionID: "session-2", Status: stringPtr(SyncStatusCompleted)})
	if err != nil {
		t.Fatalf("finish() failed: %v", err)
	}
	if len(finished.Events) != 2 || finished.Events[0].Operation != "CREATE FILE" {
		t.Fatalf("session events = %+v", finished.Events)
	}

	history := store.history(10)
	if len(history) != 2 || history[0].ID != "session-2" {
		t.Fatalf("history = %+v", history)
	}
	if limited := store.history(1); len(limited) != 1 || limited[0].ID != "session-2" {
		t.Fatalf("limited history = %+v", limited)
	}

	reloaded := newSyncSessionStore(path)
	persisted := reloaded.history(10)
	if len(persisted) != 2 || persisted[0].ID != "session-2" || len(persisted[0].Events) != 2 {
		t.Fatalf("persisted history = %+v", persisted)
	}

	reloaded.start("session-3", "Phone")
	reloadedAgain := newSyncSessionStore(path)
	current := reloadedAgain.current()
	if current == nil || current.ID != "session-3" || current.Status != SyncStatusInterrupted ||
		!strings.Contains(current.Error, "server restarted") {
		t.Fatalf("reloaded active session = %+v", current)
	}
}

func TestSyncSessionClearPreservesActiveSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync_history.json")
	store := newSyncSessionStore(path)
	store.start("session-1", "Phone")
	if _, err := store.finish(SyncSessionUpdate{SessionID: "session-1", Status: stringPtr(SyncStatusCompleted)}); err != nil {
		t.Fatalf("finish() failed: %v", err)
	}
	store.start("session-2", "Phone")

	if removed := store.clear(); removed != 1 {
		t.Fatalf("clear() removed %d sessions, want 1", removed)
	}
	history := store.history(10)
	if len(history) != 1 || history[0].ID != "session-2" || history[0].Status != SyncStatusActive {
		t.Fatalf("history after clear = %+v", history)
	}
	if current := store.current(); current == nil || current.ID != "session-2" {
		t.Fatalf("current after clear = %+v", current)
	}

	reloaded := newSyncSessionStore(path)
	persisted := reloaded.history(10)
	if len(persisted) != 1 || persisted[0].ID != "session-2" {
		t.Fatalf("persisted history after clear = %+v", persisted)
	}

	if _, err := store.finish(SyncSessionUpdate{SessionID: "session-2", Status: stringPtr(SyncStatusCompleted)}); err != nil {
		t.Fatalf("finish() active session failed: %v", err)
	}
	if removed := store.clear(); removed != 1 {
		t.Fatalf("clear() removed %d sessions, want 1", removed)
	}
	if history := store.history(10); len(history) != 0 {
		t.Fatalf("history after final clear = %+v", history)
	}
	if current := store.current(); current != nil {
		t.Fatalf("current after final clear = %+v", current)
	}
	reloaded = newSyncSessionStore(path)
	if history := reloaded.history(10); len(history) != 0 {
		t.Fatalf("persisted history after final clear = %+v", history)
	}
}

func TestSyncSessionEndpoints(t *testing.T) {
	_, pairingMgr, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	client := &http.Client{}

	unauth, err := client.Post(baseURL+"/api/sync/session/start", "application/json", bytes.NewReader([]byte(`{"device_name":"Phone"}`)))
	if err != nil {
		t.Fatalf("unauthenticated start failed: %v", err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated start status = %d, want 401", unauth.StatusCode)
	}

	pin, _ := pairingMgr.GeneratePIN()
	token, err := pairingMgr.ValidatePINAndPair(pin, "Sync-PC")
	if err != nil {
		t.Fatalf("pairing failed: %v", err)
	}

	post := func(path string, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, baseURL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("request %s failed: %v", path, err)
		}
		return resp
	}

	startResp := post("/api/sync/session/start", `{"session_id":"session-1","device_name":"Phone"}`)
	var started SyncSession
	if err := json.NewDecoder(startResp.Body).Decode(&started); err != nil {
		t.Fatalf("failed to decode start response: %v", err)
	}
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusOK || started.ID != "session-1" || started.Status != SyncStatusActive {
		t.Fatalf("start response = status=%d session=%+v", startResp.StatusCode, started)
	}

	updateResp := post("/api/sync/session/update", `{"session_id":"session-1","folder":"Music","current_item":"a.mp3","created":2,"updated":1,"deleted":1}`)
	var updated SyncSession
	if err := json.NewDecoder(updateResp.Body).Decode(&updated); err != nil {
		t.Fatalf("failed to decode update response: %v", err)
	}
	updateResp.Body.Close()
	if updateResp.StatusCode != http.StatusOK || updated.Folder != "Music" || updated.CurrentItem != "a.mp3" || updated.Created != 2 {
		t.Fatalf("update response = status=%d session=%+v", updateResp.StatusCode, updated)
	}

	currentReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/sync/session/current", nil)
	currentReq.Header.Set("Authorization", "Bearer "+token)
	currentResp, err := client.Do(currentReq)
	if err != nil {
		t.Fatalf("current request failed: %v", err)
	}
	var current SyncSession
	if err := json.NewDecoder(currentResp.Body).Decode(&current); err != nil {
		t.Fatalf("failed to decode current response: %v", err)
	}
	currentResp.Body.Close()
	if currentResp.StatusCode != http.StatusOK || current.ID != "session-1" || current.CurrentItem != "a.mp3" {
		t.Fatalf("current response = status=%d session=%+v", currentResp.StatusCode, current)
	}

	finishResp := post("/api/sync/session/finish", `{"session_id":"session-1","status":"completed","summary":"done"}`)
	var finished SyncSession
	if err := json.NewDecoder(finishResp.Body).Decode(&finished); err != nil {
		t.Fatalf("failed to decode finish response: %v", err)
	}
	finishResp.Body.Close()
	if finishResp.StatusCode != http.StatusOK || finished.Status != SyncStatusCompleted || finished.Summary != "done" {
		t.Fatalf("finish response = status=%d session=%+v", finishResp.StatusCode, finished)
	}

	historyReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/sync/session/history?limit=5", nil)
	historyReq.Header.Set("Authorization", "Bearer "+token)
	historyResp, err := client.Do(historyReq)
	if err != nil {
		t.Fatalf("history request failed: %v", err)
	}
	var history []SyncSession
	if err := json.NewDecoder(historyResp.Body).Decode(&history); err != nil {
		t.Fatalf("failed to decode history: %v", err)
	}
	historyResp.Body.Close()
	if historyResp.StatusCode != http.StatusOK || len(history) != 1 || history[0].ID != "session-1" {
		t.Fatalf("history response = status=%d history=%+v", historyResp.StatusCode, history)
	}

	clearReq, _ := http.NewRequest(http.MethodDelete, baseURL+"/api/sync/session/history", nil)
	clearReq.Header.Set("Authorization", "Bearer "+token)
	clearResp, err := client.Do(clearReq)
	if err != nil {
		t.Fatalf("clear history request failed: %v", err)
	}
	var cleared struct {
		Cleared int `json:"cleared"`
	}
	if err := json.NewDecoder(clearResp.Body).Decode(&cleared); err != nil {
		t.Fatalf("failed to decode clear history response: %v", err)
	}
	clearResp.Body.Close()
	if clearResp.StatusCode != http.StatusOK || cleared.Cleared != 1 {
		t.Fatalf("clear history response = status=%d cleared=%d", clearResp.StatusCode, cleared.Cleared)
	}

	historyReq, _ = http.NewRequest(http.MethodGet, baseURL+"/api/sync/session/history", nil)
	historyReq.Header.Set("Authorization", "Bearer "+token)
	historyResp, err = client.Do(historyReq)
	if err != nil {
		t.Fatalf("history request after clear failed: %v", err)
	}
	if err := json.NewDecoder(historyResp.Body).Decode(&history); err != nil {
		t.Fatalf("failed to decode history after clear: %v", err)
	}
	historyResp.Body.Close()
	if historyResp.StatusCode != http.StatusOK || len(history) != 0 {
		t.Fatalf("history after clear = status=%d history=%+v", historyResp.StatusCode, history)
	}

	malformedResp := post("/api/sync/session/update", "{")
	malformedResp.Body.Close()
	if malformedResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed update status = %d, want 400", malformedResp.StatusCode)
	}
	unknownResp := post("/api/sync/session/update", `{"session_id":"missing"}`)
	unknownResp.Body.Close()
	if unknownResp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown session update status = %d, want 404", unknownResp.StatusCode)
	}
}
