package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/webdav"
)

func TestSyncUploadPreservesDestinationUntilComplete(t *testing.T) {
	store, _, srv, _, _ := setupTestEnv(t)
	target := t.TempDir()
	if _, err := store.AddFolderSync("Backup", target, true); err != nil {
		t.Fatal(err)
	}
	if err := store.AddTrustedDevice("token", "test desktop"); err != nil {
		t.Fatal(err)
	}
	vfs := NewVirtualFS(store)
	locks := webdav.NewMemLS()
	dest := filepath.Join(target, "old.txt")
	if err := os.WriteFile(dest, []byte("old contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(target, "existing-dir"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "existing-dir", "keep"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, path, body, token string
		length                  int64
		status                  int
	}{
		{"unauthorized", "Backup/old.txt", "new", "", 3, http.StatusUnauthorized},
		{"ordinary share", "Docs/hello.txt", "new", "token", 3, http.StatusNotFound},
		{"truncated", "Backup/old.txt", "part", "token", 10, http.StatusConflict},
		{"directory conflict", "Backup/existing-dir", "new", "token", 3, http.StatusConflict},
		{"missing parent", "Backup/absent/new.txt", "new", "token", 3, http.StatusConflict},
		{"replace", "Backup/old.txt", "new", "token", 3, http.StatusNoContent},
		{"empty file", "Backup/empty.txt", "", "token", 0, http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, syncUploadPrefix+"/"+tt.path, strings.NewReader(tt.body))
			r.ContentLength = tt.length
			if tt.token != "" {
				r.Header.Set("Authorization", "Bearer "+tt.token)
			}
			w := httptest.NewRecorder()
			srv.handleSyncUpload(vfs, locks, w, r)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.status, w.Body)
			}
			if tt.status == http.StatusNoContent || tt.path == "Backup/old.txt" {
				want := "old contents"
				if tt.status == http.StatusNoContent {
					want = tt.body
				}
				got, err := os.ReadFile(filepath.Join(target, filepath.Base(tt.path)))
				if err != nil || string(got) != want {
					t.Fatalf("destination = %q, %v; want %q", got, err, want)
				}
			}
			if got, err := os.ReadFile(filepath.Join(target, "existing-dir", "keep")); err != nil || string(got) != "keep" {
				t.Fatalf("existing subtree was changed: %q, %v", got, err)
			}
			entries, err := os.ReadDir(target)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".apsu-stage-") {
					t.Errorf("staged file was not cleaned up: %s", entry.Name())
				}
			}
		})
	}
}
