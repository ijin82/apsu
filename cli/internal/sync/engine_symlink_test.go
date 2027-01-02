package sync

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"apsu/cli/internal/keyring"
)

func newUploadTestServer(
	t *testing.T,
	info string,
	remoteRoot string,
	uploads map[string]string,
	mu *sync.Mutex,
	mkcols *[]string,
) (string, int) {
	t.Helper()
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/info" {
				_, _ = w.Write([]byte(info))
				return
			}
			http.NotFound(w, r)
		case "PROPFIND":
			writeRemoteTree(w, remoteRoot, nil, map[string]bool{remoteRoot: true})
		case "MKCOL":
			mu.Lock()
			*mkcols = append(*mkcols, r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploads[strings.TrimPrefix(r.URL.Path, "/")] = string(data)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			destURL, err := url.Parse(r.Header.Get("Destination"))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			src := strings.TrimPrefix(r.URL.Path, "/")
			dest := strings.TrimPrefix(destURL.Path, "/")
			mu.Lock()
			if data, ok := uploads[src]; ok {
				uploads[dest] = data
				delete(uploads, src)
				mu.Unlock()
				w.WriteHeader(http.StatusCreated)
			} else {
				mu.Unlock()
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
	return syncTestServer(t, handler)
}

func TestResolveSyncRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Real")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("failed to create directory: %v", err)
	}
	link := filepath.Join(t.TempDir(), "Link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}

	resolved, err := resolveSyncRoot(link)
	if err != nil {
		t.Fatalf("resolveSyncRoot() failed: %v", err)
	}
	expected, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("failed to resolve expected dir: %v", err)
	}
	if resolved != filepath.Clean(expected) {
		t.Fatalf("resolveSyncRoot() = %q, want %q", resolved, expected)
	}

	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}
	if _, err := resolveSyncRoot(file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("resolveSyncRoot(file) error = %v", err)
	}
	if _, err := resolveSyncRoot(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("resolveSyncRoot(missing) succeeded")
	}
	broken := filepath.Join(t.TempDir(), "Broken")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing-target"), broken); err == nil {
		if _, err := resolveSyncRoot(broken); err == nil {
			t.Fatal("resolveSyncRoot(broken symlink) succeeded")
		}
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		unreadable := filepath.Join(t.TempDir(), "Unreadable")
		if err := os.MkdirAll(unreadable, 0755); err != nil {
			t.Fatalf("failed to create unreadable dir: %v", err)
		}
		if err := os.Chmod(unreadable, 0000); err != nil {
			t.Fatalf("failed to chmod unreadable dir: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0755) })
		if _, err := resolveSyncRoot(unreadable); err == nil || !strings.Contains(err.Error(), "cannot be read") {
			t.Fatalf("resolveSyncRoot(unreadable) error = %v", err)
		}
	}
}

func TestSyncRootSymlinkToDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	realDir := filepath.Join(t.TempDir(), "Real")
	if err := os.MkdirAll(filepath.Join(realDir, "Sub"), 0755); err != nil {
		t.Fatalf("failed to create source dirs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "a.txt"), []byte("A"), 0644); err != nil {
		t.Fatalf("failed to write a.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "Sub", "b.txt"), []byte("B"), 0644); err != nil {
		t.Fatalf("failed to write b.txt: %v", err)
	}
	linkDir := filepath.Join(t.TempDir(), "Link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}
	if err := keyring.SetSyncMapping("LinkPhone", "Docs", linkDir); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"LinkPhone","folders":[{"id":"1","name":"Docs","is_sync":true}]}`
	uploads := make(map[string]string)
	var mu sync.Mutex
	var mkcols []string
	ip, port := newUploadTestServer(t, info, "Docs", uploads, &mu, &mkcols)

	logPath := filepath.Join(t.TempDir(), "sync.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	engine := NewSyncEngine(logger)
	stats, _, err := engine.SyncDevice("LinkPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.CreatedCount != 2 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	mu.Lock()
	defer mu.Unlock()
	if uploads["Docs/a.txt"] != "A" || uploads["Docs/Sub/b.txt"] != "B" {
		t.Fatalf("uploads = %#v", uploads)
	}
	logText, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	if !strings.Contains(string(logText), linkDir) || !strings.Contains(string(logText), realDir) {
		t.Fatalf("log should contain configured and resolved roots:\n%s", string(logText))
	}
}

func TestSyncNestedSymlinkedDirectoryInsideRoot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := filepath.Join(t.TempDir(), "Root")
	if err := os.MkdirAll(filepath.Join(root, "real", "sub"), 0755); err != nil {
		t.Fatalf("failed to create source dirs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "normal.txt"), []byte("N"), 0644); err != nil {
		t.Fatalf("failed to write normal.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "real", "sub", "file.txt"), []byte("F"), 0644); err != nil {
		t.Fatalf("failed to write file.txt: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "real", "sub"), filepath.Join(root, "linked")); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}
	if err := keyring.SetSyncMapping("NestedPhone", "Docs", root); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"NestedPhone","folders":[{"id":"1","name":"Docs","is_sync":true}]}`
	uploads := make(map[string]string)
	var mu sync.Mutex
	var mkcols []string
	ip, port := newUploadTestServer(t, info, "Docs", uploads, &mu, &mkcols)

	engine := NewSyncEngine(nil)
	stats, _, err := engine.SyncDevice("NestedPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.CreatedCount != 3 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	mu.Lock()
	uploadNames := make([]string, 0, len(uploads))
	for name := range uploads {
		uploadNames = append(uploadNames, name)
	}
	mu.Unlock()
	joined := strings.Join(uploadNames, ",")
	for _, want := range []string{"Docs/normal.txt", "Docs/real/sub/file.txt", "Docs/linked/file.txt"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("uploads %q do not contain %q", joined, want)
		}
	}
}

func TestSyncSkipsExternalAndBrokenSymlinks(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := filepath.Join(t.TempDir(), "Root")
	outside := filepath.Join(t.TempDir(), "Outside")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatalf("failed to create root: %v", err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatalf("failed to create outside: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "normal.txt"), []byte("N"), 0644); err != nil {
		t.Fatalf("failed to write normal.txt: %v", err)
	}
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("SECRET"), 0600); err != nil {
		t.Fatalf("failed to write outside file: %v", err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(root, "external.txt")); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "missing.txt"), filepath.Join(root, "broken.txt")); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}
	if err := keyring.SetSyncMapping("SymlinkPhone", "Docs", root); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"SymlinkPhone","folders":[{"id":"1","name":"Docs","is_sync":true}]}`
	uploads := make(map[string]string)
	var mu sync.Mutex
	var mkcols []string
	ip, port := newUploadTestServer(t, info, "Docs", uploads, &mu, &mkcols)
	logPath := filepath.Join(t.TempDir(), "sync.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}

	engine := NewSyncEngine(logger)
	stats, _, err := engine.SyncDevice("SymlinkPhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.CreatedCount != 1 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	mu.Lock()
	if len(uploads) != 1 || uploads["Docs/normal.txt"] != "N" {
		t.Fatalf("uploads = %#v", uploads)
	}
	mu.Unlock()

	logText, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	if !strings.Contains(string(logText), "points outside source folder") || !strings.Contains(string(logText), "Broken symlink") {
		t.Fatalf("log missing symlink skip reasons:\n%s", string(logText))
	}
}

func TestSyncSkipsSymlinkCycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := filepath.Join(t.TempDir(), "Root")
	if err := os.MkdirAll(filepath.Join(root, "a"), 0755); err != nil {
		t.Fatalf("failed to create source dirs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "top.txt"), []byte("T"), 0644); err != nil {
		t.Fatalf("failed to write top.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "file.txt"), []byte("F"), 0644); err != nil {
		t.Fatalf("failed to write file.txt: %v", err)
	}
	if err := os.Symlink(root, filepath.Join(root, "a", "back")); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}
	if err := keyring.SetSyncMapping("CyclePhone", "Docs", root); err != nil {
		t.Fatalf("failed to set mapping: %v", err)
	}

	const info = `{"name":"CyclePhone","folders":[{"id":"1","name":"Docs","is_sync":true}]}`
	uploads := make(map[string]string)
	var mu sync.Mutex
	var mkcols []string
	ip, port := newUploadTestServer(t, info, "Docs", uploads, &mu, &mkcols)
	logPath := filepath.Join(t.TempDir(), "sync.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}

	engine := NewSyncEngine(logger)
	stats, _, err := engine.SyncDevice("CyclePhone", ip, port, "token")
	if err != nil {
		t.Fatalf("SyncDevice() failed: %v", err)
	}
	if stats.CreatedCount != 2 || stats.ErrorCount != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	mu.Lock()
	if len(uploads) != 2 {
		t.Fatalf("uploads = %#v", uploads)
	}
	if _, ok := uploads["Docs/a/back/file.txt"]; ok {
		t.Fatal("cycle symlink content was uploaded")
	}
	mu.Unlock()
	for _, mkcol := range mkcols {
		if strings.Contains(mkcol, "a/back") {
			t.Fatalf("cycle symlink directory was created: %q", mkcol)
		}
	}
	logText, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}
	if !strings.Contains(string(logText), "Symlink cycle") {
		t.Fatalf("log missing symlink cycle reason:\n%s", string(logText))
	}
}
