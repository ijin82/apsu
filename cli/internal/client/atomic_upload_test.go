package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestIsAtomicUploadTemp(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{path: "Music/.apsu-tmp-123-track.mp3", want: true},
		{path: "/Music/.apsu-tmp-123-track.mp3", want: true},
		{path: "Music/track.mp3", want: false},
		{path: "Music/notes/.apsu-tmp-1-note.txt/", want: true},
		{path: "Music/file.apsu-tmp-123", want: false},
	}
	for _, tt := range tests {
		if got := IsAtomicUploadTemp(tt.path); got != tt.want {
			t.Fatalf("IsAtomicUploadTemp(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestUploadFileAtomicSecure(t *testing.T) {
	localPath := filepath.Join(t.TempDir(), "track.txt")
	if err := os.WriteFile(localPath, []byte("complete content"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}

	var mu sync.Mutex
	files := make(map[string]string)
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		src := strings.TrimPrefix(r.URL.Path, "/")
		methods = append(methods, r.Method)
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			files[src] = string(body)
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			destURL, err := url.Parse(r.Header.Get("Destination"))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			dest := strings.TrimPrefix(destURL.Path, "/")
			content, ok := files[src]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			files[dest] = content
			delete(files, src)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	if err := UploadFileAtomicSecure(ip, port, 0, "", "token", "/Music/track.txt", localPath); err != nil {
		t.Fatalf("UploadFileAtomicSecure() failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if got := files["Music/track.txt"]; got != "complete content" {
		t.Fatalf("final remote content = %q", got)
	}
	for name := range files {
		if IsAtomicUploadTemp(name) {
			t.Fatalf("temporary upload left behind: %q", name)
		}
	}
	if len(methods) != 2 || methods[0] != http.MethodPut || methods[1] != "MOVE" {
		t.Fatalf("upload methods = %v", methods)
	}
}

func TestUploadFileAtomicSecureCleansUpOnMoveFailure(t *testing.T) {
	localPath := filepath.Join(t.TempDir(), "track.txt")
	if err := os.WriteFile(localPath, []byte("complete content"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}

	var mu sync.Mutex
	files := make(map[string]string)
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		src := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			files[src] = string(body)
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			w.WriteHeader(http.StatusInternalServerError)
		case http.MethodDelete:
			deleted = append(deleted, src)
			delete(files, src)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	err := UploadFileAtomicSecure(ip, port, 0, "", "token", "/Music/track.txt", localPath)
	if err == nil || !strings.Contains(err.Error(), "atomic replace of Music/track.txt failed") {
		t.Fatalf("UploadFileAtomicSecure() error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := files["Music/track.txt"]; ok {
		t.Fatal("destination file was created despite the failed MOVE")
	}
	for name := range files {
		if IsAtomicUploadTemp(name) {
			t.Fatalf("temporary upload left behind: %q", name)
		}
	}
	if len(deleted) != 1 || !IsAtomicUploadTemp(deleted[0]) {
		t.Fatalf("deleted paths = %v", deleted)
	}
}

func TestUploadFileAtomicSecureCleansUpOnUploadFailure(t *testing.T) {
	localPath := filepath.Join(t.TempDir(), "track.txt")
	if err := os.WriteFile(localPath, []byte("complete content"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}

	var mu sync.Mutex
	var putPaths, deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		src := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case http.MethodPut:
			putPaths = append(putPaths, src)
			w.WriteHeader(http.StatusInternalServerError)
		case http.MethodDelete:
			deleted = append(deleted, src)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	if err := UploadFileAtomicSecure(ip, port, 0, "", "token", "/Music/track.txt", localPath); err == nil {
		t.Fatal("UploadFileAtomicSecure() succeeded despite a failed PUT")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(putPaths) != 1 || !IsAtomicUploadTemp(putPaths[0]) {
		t.Fatalf("PUT paths = %v", putPaths)
	}
	if len(deleted) != 1 || deleted[0] != putPaths[0] {
		t.Fatalf("deleted paths = %v, want %q", deleted, putPaths[0])
	}
}
