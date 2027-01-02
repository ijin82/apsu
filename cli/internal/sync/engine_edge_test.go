package sync

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"apsu/cli/internal/keyring"
)

func syncTestServer(t *testing.T, handler http.HandlerFunc) (string, int) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("failed to parse test server URL: %v", err)
	}
	host, portString, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("failed to split test server host/port: %v", err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatalf("failed to parse test server port: %v", err)
	}
	return host, port
}

func writeRemoteTree(w http.ResponseWriter, root string, files map[string]string, dirs map[string]bool) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = fmt.Fprint(w, `<?xml version="1.0"?><multistatus>`)
	_, _ = fmt.Fprintf(w, `<response><href>/%s/</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>`, root)
	for name, content := range files {
		_, _ = fmt.Fprintf(w, `<response><href>/%s</href><propstat><prop><resourcetype/><getcontentlength>%d</getcontentlength><getlastmodified>%s</getlastmodified></prop><status>HTTP/1.1 200 OK</status></propstat></response>`,
			name, len(content), time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat))
	}
	for dir := range dirs {
		if dir == root {
			continue
		}
		_, _ = fmt.Fprintf(w, `<response><href>/%s/</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>`, dir)
	}
	_, _ = fmt.Fprint(w, `</multistatus>`)
}

func TestSyncDeviceNoSyncFolders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const info = `{"name":"NoSyncPhone","folders":[{"id":"1","name":"Music","is_sync":false}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			_, _ = w.Write([]byte(info))
			return
		}
		http.NotFound(w, r)
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("NoSyncPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats != (SyncStats{}) {
		t.Fatalf("stats = %+v, want zero", stats)
	}
	if summary != "No syncable folders found on phone" {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSyncDeviceSkipsInvalidMappings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const info = `{"name":"SkipPhone","folders":[
		{"id":"1","name":"Missing","is_sync":true},
		{"id":"2","name":"Empty","is_sync":true},
		{"id":"3","name":"Protected","is_sync":true},
		{"id":"4","name":"NotDir","is_sync":true}]}`

	notDir := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(notDir, []byte("not a directory"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}
	if err := keyring.SetSyncMapping("SkipPhone", "Missing", filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatalf("failed to set Missing mapping: %v", err)
	}
	if err := keyring.SetSyncMapping("SkipPhone", "Protected", "/etc"); err != nil {
		t.Fatalf("failed to set Protected mapping: %v", err)
	}
	if err := keyring.SetSyncMapping("SkipPhone", "NotDir", notDir); err != nil {
		t.Fatalf("failed to set NotDir mapping: %v", err)
	}

	var nonInfoRequests atomic.Int32
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			_, _ = w.Write([]byte(info))
			return
		}
		nonInfoRequests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("SkipPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.SkippedCount != 4 || stats.CreatedCount != 0 || stats.DeletedCount != 0 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if !strings.Contains(summary, "4 skipped") {
		t.Fatalf("summary = %q", summary)
	}
	if nonInfoRequests.Load() != 0 {
		t.Fatalf("unexpected non-info requests: %d", nonInfoRequests.Load())
	}
}

func TestSyncDeviceFetchInfoErrorLogsFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	logPath := filepath.Join(t.TempDir(), "sync.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	engine := NewSyncEngine(logger)
	if _, _, err := engine.SyncDevice("FailurePhone", ip, port, "token"); err == nil || !strings.Contains(err.Error(), "failed to fetch device info") {
		t.Fatalf("SyncDevice() error = %v", err)
	}
	logText, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	if !strings.Contains(string(logText), "=== END SYNC SESSION (FAILED:") {
		t.Fatalf("log missing failed footer: %s", string(logText))
	}
}

func TestSyncDeviceUpdatesFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "file1.txt"), []byte("new content"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := keyring.SetSyncMapping("UpdatePhone", "Music", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	remoteFiles := map[string]string{"Music/file1.txt": "old"}
	var uploadedContent string
	const info = `{"name":"UpdatePhone","folders":[{"id":"1","name":"Music","is_sync":true}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Music", remoteFiles, map[string]bool{"Music": true})
		case http.MethodPost:
			data, _ := io.ReadAll(r.Body)
			uploadedContent = string(data)
			remoteFiles[strings.TrimPrefix(r.URL.Path, "/api/sync/upload/")] = uploadedContent
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	})

	engine := NewSyncEngine(nil)
	stats, _, err := engine.SyncDevice("UpdatePhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.UpdatedCount != 1 || stats.CreatedCount != 0 || stats.DeletedCount != 0 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if uploadedContent != "new content" {
		t.Fatalf("uploaded content = %q", uploadedContent)
	}
}

func TestSyncDeviceUploadErrorAndConnectionLost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "file1.txt"), []byte("data"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := keyring.SetSyncMapping("UploadPhone", "Music", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	var infoStatus atomic.Int32
	infoStatus.Store(http.StatusOK)
	const info = `{"name":"UploadPhone","folders":[{"id":"1","name":"Music","is_sync":true}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				w.WriteHeader(int(infoStatus.Load()))
				if infoStatus.Load() == http.StatusOK {
					_, _ = w.Write([]byte(info))
				}
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Music", nil, map[string]bool{"Music": true})
		case http.MethodPost:
			w.WriteHeader(http.StatusInternalServerError)
			infoStatus.Store(http.StatusInternalServerError)
		}
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("UploadPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.ErrorCount != 1 || stats.CreatedCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if !strings.Contains(summary, "connection to device lost") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSyncDevicePreservesRemoteFilesWhenUploadFails(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "new.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := keyring.SetSyncMapping("LegacyPhone", "Music", local); err != nil {
		t.Fatal(err)
	}
	var deletions atomic.Int32
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"name":"LegacyPhone","folders":[{"name":"Music","is_sync":true}]}`))
		case "PROPFIND":
			writeRemoteTree(w, "Music", map[string]string{"Music/old.txt": "old"}, map[string]bool{"Music": true})
		case http.MethodDelete:
			deletions.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	stats, summary, err := NewSyncEngine(nil).SyncDevice("LegacyPhone", ip, port, "token")
	if err != nil || stats.ErrorCount == 0 || !strings.Contains(summary, "deletions aborted") || deletions.Load() != 0 {
		t.Fatalf("stats=%+v summary=%q error=%v deletes=%d", stats, summary, err, deletions.Load())
	}
}

func TestSyncDeviceDeleteError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "new.txt"), []byte("new"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := keyring.SetSyncMapping("DeletePhone", "Music", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"DeletePhone","folders":[{"id":"1","name":"Music","is_sync":true}]}`
	remoteFiles := map[string]string{"Music/old.txt": "old"}
	logPath := filepath.Join(t.TempDir(), "sync.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Music", remoteFiles, map[string]bool{"Music": true})
		case http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	engine := NewSyncEngine(logger)
	stats, _, err := engine.SyncDevice("DeletePhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.ErrorCount != 1 || stats.DeletedCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	logText, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	if !strings.Contains(string(logText), "DELETE FILE ERROR") {
		t.Fatalf("log missing delete error: %s", string(logText))
	}
}

func TestSyncDeviceCreatesAndDeletesDirectories(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(filepath.Join(localDir, "NewDir"), 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := keyring.SetSyncMapping("DirPhone", "Music", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"DirPhone","folders":[{"id":"1","name":"Music","is_sync":true}]}`
	var methods []string
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Music", nil, map[string]bool{"Music": true, "Music/OldDir": true})
		case "MKCOL":
			methods = append(methods, r.Method+" "+r.URL.Path)
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			methods = append(methods, r.Method+" "+r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	})

	engine := NewSyncEngine(nil)
	stats, _, err := engine.SyncDevice("DirPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.ErrorCount != 0 || stats.DeletedCount != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	joined := strings.Join(methods, "\n")
	if !strings.Contains(joined, "MKCOL /Music/NewDir") || !strings.Contains(joined, "DELETE /Music/OldDir") {
		t.Fatalf("directory operations = %q", joined)
	}
}

func TestSyncPreflightDoesNotModifyRejectedTargets(t *testing.T) {
	for _, tc := range []struct {
		name              string
		localFiles        []string
		localDirs         []string
		remoteFiles       []string
		remoteDirs        []string
		allowMassDeletion bool
		want              string
	}{
		{"original denominator", nil, []string{"a", "b", "c", "d", "e", "f"}, []string{"old1", "old2", "old3", "old4", "old5", "old6"}, nil, false, "delete 6 of 6"},
		{"file replaces directory", []string{"reports"}, nil, []string{"reports/keep"}, []string{"reports"}, true, "local file conflicts with remote directory"},
		{"directory replaces file", nil, []string{"reports"}, []string{"reports"}, nil, true, "local directory conflicts with remote file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			localDir := t.TempDir()
			for _, d := range tc.localDirs {
				if err := os.Mkdir(filepath.Join(localDir, d), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range tc.localFiles {
				if err := os.WriteFile(filepath.Join(localDir, f), []byte("new"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := keyring.SetSyncMapping("PreflightPhone", "Backup", localDir); err != nil {
				t.Fatal(err)
			}
			remoteFiles := make(map[string]string)
			remoteDirs := map[string]bool{"Backup": true}
			for _, f := range tc.remoteFiles {
				remoteFiles["Backup/"+f] = "old"
			}
			for _, d := range tc.remoteDirs {
				remoteDirs["Backup/"+d] = true
			}
			var writes atomic.Int32
			ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case http.MethodGet:
					_, _ = w.Write([]byte(`{"name":"PreflightPhone","folders":[{"name":"Backup","is_sync":true}]}`))
				case "PROPFIND":
					writeRemoteTree(w, "Backup", remoteFiles, remoteDirs)
				default:
					writes.Add(1)
					w.WriteHeader(http.StatusNoContent)
				}
			})
			e := NewSyncEngine(nil)
			e.AllowMassDeletion = tc.allowMassDeletion
			stats, summary, err := e.SyncDevice("PreflightPhone", ip, port, "token")
			if err != nil || writes.Load() != 0 || stats.DeletedCount != 0 || stats.ErrorCount != 1 || !strings.Contains(summary, tc.want) {
				t.Fatalf("writes=%d stats=%+v summary=%q err=%v", writes.Load(), stats, summary, err)
			}
		})
	}
}

func TestSyncDeviceReportsFailedScanInBothHistories(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := keyring.SetSyncMapping("ScanPhone", "Backup", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var finishStatus atomic.Value
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/info":
			_, _ = w.Write([]byte(`{"name":"ScanPhone","folders":[{"name":"Backup","is_sync":true}]}`))
		case "/api/sync/session/start", "/api/sync/session/update":
			_, _ = w.Write([]byte(`{}`))
		case "/api/sync/session/finish":
			var update struct {
				Status string `json:"status"`
				Errors int    `json:"errors"`
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil || update.Errors != 1 {
				t.Errorf("finish errors=%d decode=%v", update.Errors, err)
			}
			finishStatus.Store(update.Status)
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	logPath := filepath.Join(t.TempDir(), "sync_history.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatal(err)
	}
	stats, summary, err := NewSyncEngineWithProgress(logger).SyncDevice("ScanPhone", ip, port, "token")
	if err != nil || stats.ErrorCount != 1 || !strings.Contains(summary, "PROPFIND failed") || finishStatus.Load() != "warning" {
		t.Fatalf("stats=%+v summary=%q err=%v phone status=%v", stats, summary, err, finishStatus.Load())
	}
	history, err := ReadHistory(logPath, 10)
	if err != nil || len(history) != 1 || history[0].StatusCode != "warning" {
		t.Fatalf("desktop history=%+v err=%v", history, err)
	}
}

func TestSyncDeviceMassDeletionSafetyRule(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "new.txt"), []byte("new"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := keyring.SetSyncMapping("SafetyPhone", "Backup", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	remoteFiles := map[string]string{
		"Backup/a.txt": "a",
		"Backup/b.txt": "b",
		"Backup/c.txt": "c",
		"Backup/d.txt": "d",
		"Backup/e.txt": "e",
	}
	const info = `{"name":"SafetyPhone","folders":[{"id":"1","name":"Backup","is_sync":true}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Backup", remoteFiles, map[string]bool{"Backup": true})
		case http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			t.Fatal("DELETE must not be called when the mass-deletion guard aborts")
		}
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("SafetyPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.DeletedCount != 0 {
		t.Fatalf("DeletedCount = %d, want 0", stats.DeletedCount)
	}
	if !strings.Contains(summary, "deletions aborted") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSyncDeviceMassDeletionCountsDirectories(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "keep.txt"), []byte("keep"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := keyring.SetSyncMapping("DirSafetyPhone", "Backup", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	remoteDirs := map[string]bool{
		"Backup":    true,
		"Backup/d1": true,
		"Backup/d2": true,
		"Backup/d3": true,
		"Backup/d4": true,
		"Backup/d5": true,
	}
	const info = `{"name":"DirSafetyPhone","folders":[{"id":"1","name":"Backup","is_sync":true}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Backup", nil, remoteDirs)
		case http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case "DELETE":
			t.Fatal("DELETE must not be called when the directory mass-deletion guard aborts")
		}
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("DirSafetyPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.DeletedCount != 0 {
		t.Fatalf("DeletedCount = %d, want 0", stats.DeletedCount)
	}
	if !strings.Contains(summary, "deletions aborted") || !strings.Contains(summary, "files/directories") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSyncDeviceMassDeletionExactlyHalfAllowed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	remoteFiles := map[string]string{}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(localDir, name), []byte(name), 0644); err != nil {
			t.Fatalf("failed to write local file: %v", err)
		}
		remoteFiles["Backup/"+name] = name
	}
	for _, name := range []string{"d.txt", "e.txt", "f.txt"} {
		remoteFiles["Backup/"+name] = name
	}
	if err := keyring.SetSyncMapping("HalfPhone", "Backup", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"HalfPhone","folders":[{"id":"1","name":"Backup","is_sync":true}]}`
	var deletes []string
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Backup", remoteFiles, map[string]bool{"Backup": true})
		case http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case "DELETE":
			deletes = append(deletes, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	})

	engine := NewSyncEngine(nil)
	stats, summary, err := engine.SyncDevice("HalfPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.DeletedCount != 3 {
		t.Fatalf("DeletedCount = %d, want 3 (summary: %s)", stats.DeletedCount, summary)
	}
	if len(deletes) != 3 {
		t.Fatalf("DELETE requests = %v", deletes)
	}
}

func TestSyncDeviceMassDeletionOverride(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := filepath.Join(t.TempDir(), "Local")
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("failed to create local dir: %v", err)
	}
	if err := keyring.SetSyncMapping("OverridePhone", "Backup", localDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}
	remoteFiles := map[string]string{
		"Backup/1.txt": "1",
		"Backup/2.txt": "2",
		"Backup/3.txt": "3",
		"Backup/4.txt": "4",
		"Backup/5.txt": "5",
	}
	const info = `{"name":"OverridePhone","folders":[{"id":"1","name":"Backup","is_sync":true}]}`
	ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, "Backup", remoteFiles, map[string]bool{"Backup": true})
		case "DELETE":
			w.WriteHeader(http.StatusNoContent)
		}
	})

	engine := NewSyncEngine(nil)
	engine.AllowMassDeletion = true
	stats, summary, err := engine.SyncDevice("OverridePhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.DeletedCount != 5 {
		t.Fatalf("DeletedCount = %d, want 5 (summary: %s)", stats.DeletedCount, summary)
	}
}

func TestSyncDeviceProtectsFilesWithTemporaryLookingNames(t *testing.T) {
	for _, name := range []string{".apsu-tmp-123-notes.txt", ".apsu-stage-0123456789abcdef"} {
		t.Run(name, func(t *testing.T) {
			for _, matchingLocal := range []bool{false, true} {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				local := t.TempDir()
				if matchingLocal {
					if err := os.WriteFile(filepath.Join(local, name), []byte("new notes"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := keyring.SetSyncMapping("RecoveryPhone", "Backup", local); err != nil {
					t.Fatal(err)
				}
				var deletes, uploads atomic.Int32
				ip, port := syncTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					switch r.Method {
					case http.MethodGet:
						_, _ = w.Write([]byte(`{"name":"RecoveryPhone","folders":[{"name":"Backup","is_sync":true}]}`))
					case "PROPFIND":
						writeRemoteTree(w, "Backup", map[string]string{"Backup/" + name: "old"}, map[string]bool{"Backup": true})
					case http.MethodPost:
						uploads.Add(1)
						w.WriteHeader(http.StatusInternalServerError)
					case http.MethodDelete:
						deletes.Add(1)
						w.WriteHeader(http.StatusNoContent)
					}
				})
				stats, summary, err := NewSyncEngine(nil).SyncDevice("RecoveryPhone", ip, port, "token")
				if err != nil || deletes.Load() != 0 || stats.DeletedCount != 0 || !strings.Contains(summary, "deletions aborted") || (uploads.Load() == 1) != matchingLocal {
					t.Fatalf("matching=%v deletes=%d uploads=%d stats=%+v summary=%q err=%v", matchingLocal, deletes.Load(), uploads.Load(), stats, summary, err)
				}
			}
		})
	}
}

func TestSyncLoggerFormattingAndDefaultPath(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	path, err := GetLogPath()
	if err != nil {
		t.Fatalf("GetLogPath() failed: %v", err)
	}
	if path != filepath.Join(configHome, "apsu", "sync_history.log") {
		t.Fatalf("GetLogPath() = %q", path)
	}

	logger, err := NewSyncLogger("")
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "a.txt", "5 bytes")
	logger.Log("Music", "DELETE FILE", "b.txt", "")
	logger.LogInfo("Music", "note")
	if err := logger.EndSession("SUCCESS", "done"); err != nil {
		t.Fatalf("EndSession() failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"=== SYNC SESSION:",
		"[Device: Phone] ===",
		`CREATE FILE "a.txt" (5 bytes)`,
		`DELETE FILE "b.txt"`,
		"note",
		"=== END SYNC SESSION (SUCCESS: done) ===",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("log missing %q:\n%s", want, text)
		}
	}
}

func TestSyncLoggerWriteError(t *testing.T) {
	missingDir := filepath.Join(t.TempDir(), "missing")
	logger, err := NewSyncLogger(filepath.Join(missingDir, "sync.log"))
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	if err := logger.EndSession("SUCCESS", "done"); err == nil {
		t.Fatal("EndSession() succeeded for a missing directory")
	}
}
