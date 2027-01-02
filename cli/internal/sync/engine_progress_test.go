package sync

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"apsu/cli/internal/keyring"
)

func TestSyncEngineReportsProgress(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := filepath.Join(t.TempDir(), "Root")
	if err := os.MkdirAll(filepath.Join(root, "Sub"), 0755); err != nil {
		t.Fatalf("failed to create source dirs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("A"), 0644); err != nil {
		t.Fatalf("failed to write a.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "Sub", "b.txt"), []byte("B"), 0644); err != nil {
		t.Fatalf("failed to write b.txt: %v", err)
	}
	if err := keyring.SetSyncMapping("ProgressPhone", "Docs", root); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"ProgressPhone","folders":[{"id":"1","name":"Docs","is_sync":true}]}`
	var mu sync.Mutex
	var starts, updates, finishes []map[string]any
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		record := func(dst *[]map[string]any) {
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			mu.Lock()
			*dst = append(*dst, payload)
			mu.Unlock()
		}
		switch r.URL.Path {
		case "/api/info":
			_, _ = w.Write([]byte(info))
		case "/api/sync/session/start":
			record(&starts)
			_, _ = w.Write([]byte(`{}`))
		case "/api/sync/session/update":
			record(&updates)
			_, _ = w.Write([]byte(`{}`))
		case "/api/sync/session/finish":
			record(&finishes)
			_, _ = w.Write([]byte(`{}`))
		default:
			switch r.Method {
			case "PROPFIND":
				writeRemoteTree(w, "Docs", nil, map[string]bool{"Docs": true})
			case "MKCOL":
				w.WriteHeader(http.StatusCreated)
			case http.MethodPut:
				_, _ = io.Copy(io.Discard, r.Body)
				w.WriteHeader(http.StatusCreated)
			case "MOVE":
				w.WriteHeader(http.StatusCreated)
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}
	})

	engine := NewSyncEngineWithProgress(nil)
	stats, _, err := engine.SyncDevice("ProgressPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.CreatedCount != 2 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(starts) != 1 || len(finishes) != 1 || len(updates) == 0 {
		t.Fatalf("session requests = starts=%d updates=%d finishes=%d", len(starts), len(updates), len(finishes))
	}
	if starts[0]["device_name"] != "ProgressPhone" {
		t.Fatalf("start payload = %#v", starts[0])
	}
	sessionID, _ := starts[0]["session_id"].(string)
	if sessionID == "" {
		t.Fatal("start payload has no session_id")
	}
	if finishes[0]["session_id"] != sessionID || finishes[0]["status"] != "completed" {
		t.Fatalf("finish payload = %#v", finishes[0])
	}
	if finishes[0]["created"] != float64(2) {
		t.Fatalf("finish payload created = %#v, want 2", finishes[0]["created"])
	}
	if finishes[0]["total_ops"] != float64(3) || finishes[0]["processed_ops"] != float64(3) {
		t.Fatalf("finish payload progress = total=%#v processed=%#v, want 3/3", finishes[0]["total_ops"], finishes[0]["processed_ops"])
	}
	foundFolder := false
	for _, update := range updates {
		if update["session_id"] != sessionID {
			t.Fatalf("update payload has wrong session id: %#v", update)
		}
		if update["folder"] == "Docs" {
			foundFolder = true
		}
		if item, ok := update["current_item"].(string); ok && strings.Contains(item, "a.txt") {
			// The forced folder-end update may have an empty item; other updates carry the item.
			foundFolder = true
		}
	}
	if !foundFolder {
		t.Fatalf("updates do not mention the folder/item: %#v", updates)
	}
}
