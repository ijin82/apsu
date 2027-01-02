package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIsAtomicUploadTemp(t *testing.T) {
	for path, want := range map[string]bool{
		"Music/.apsu-tmp-123-track.mp3":     true,
		"/Music/.apsu-tmp-123-track.mp3":    true,
		"Music/track.mp3":                   false,
		"Music/notes/.apsu-tmp-1-note.txt/": true,
		"Music/file.apsu-tmp-123":           false,
	} {
		if got := IsAtomicUploadTemp(path); got != want {
			t.Errorf("IsAtomicUploadTemp(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestUploadFileAtomicSecure(t *testing.T) {
	for _, tt := range []struct {
		name, contents string
		status         int
	}{
		{"replace", "complete content", http.StatusNoContent},
		{"empty file", "", http.StatusNoContent},
		{"server rejects replacement", "complete content", http.StatusConflict},
		{"legacy WebDAV server", "complete content", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			localPath := filepath.Join(t.TempDir(), "track.txt")
			if err := os.WriteFile(localPath, []byte(tt.contents), 0600); err != nil {
				t.Fatal(err)
			}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodPost || r.URL.EscapedPath() != "/api/sync/upload/Music/My%20Track.txt" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Error("missing authorization")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || r.ContentLength != int64(len(tt.contents)) || string(body) != tt.contents {
					t.Errorf("body=%q length=%d err=%v", body, r.ContentLength, err)
				}
				w.WriteHeader(tt.status)
			}))
			defer server.Close()
			ip, port := serverAddress(t, server)
			err := UploadFileAtomicSecure(ip, port, 0, "", "token", "/Music/My Track.txt", localPath)
			if tt.status == http.StatusNoContent && err != nil || tt.status != http.StatusNoContent && (err == nil || !strings.Contains(err.Error(), "atomic upload")) {
				t.Fatalf("status=%d err=%v", tt.status, err)
			}
			if requests.Load() != 1 {
				t.Fatalf("expected one request without a WebDAV fallback, got %d", requests.Load())
			}
		})
	}
}
