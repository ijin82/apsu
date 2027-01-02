package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"apsu/core/internal/storage"
)

func TestWebDAVRejectsAmbiguousShareNames(t *testing.T) {
	store, _, _, _, second := setupTestEnv(t)
	for _, name := range []string{"docs", "", ".", "..", "a/b", "a\\b"} {
		if _, err := store.AddFolder(name, t.TempDir()); err == nil {
			t.Fatalf("AddFolder accepted %q", name)
		}
	}
	cfg := store.GetConfig()
	cfg.Folders = append(cfg.Folders, storage.SharedFolder{ID: "legacy", Name: "dOcS", Path: second, IsSync: true})
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(store.ConfigDir(), "apsu_config.json")
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(config, future, future); err != nil {
		t.Fatal(err)
	}
	vfs := NewVirtualFS(store)
	if _, err := vfs.Stat(context.Background(), "/docs/hello.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ambiguous path remains addressable: %v", err)
	}
	if _, err := vfs.Stat(context.Background(), "/photos"); err != nil {
		t.Fatalf("unique share rejected: %v", err)
	}
}
