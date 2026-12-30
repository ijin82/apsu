package server

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"apsu/core/internal/storage"
)

func setupTestVFS(t *testing.T) (*VirtualFS, string, string) {
	t.Helper()
	tempDir := t.TempDir()
	configDir := filepath.Join(tempDir, "config")
	docsDir := filepath.Join(tempDir, "Docs")
	musicDir := filepath.Join(tempDir, "Music")
	if err := os.MkdirAll(docsDir, 0755); err != nil {
		t.Fatalf("failed to create Docs dir: %v", err)
	}
	if err := os.MkdirAll(musicDir, 0755); err != nil {
		t.Fatalf("failed to create Music dir: %v", err)
	}
	store, err := storage.NewManager(configDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	if _, err := store.AddFolder("Docs", docsDir); err != nil {
		t.Fatalf("failed to add Docs folder: %v", err)
	}
	if _, err := store.AddFolder("Music", musicDir); err != nil {
		t.Fatalf("failed to add Music folder: %v", err)
	}
	return NewVirtualFS(store), docsDir, musicDir
}

func TestSplitPath(t *testing.T) {
	tests := []struct {
		input   string
		wantTop string
		wantSub string
	}{
		{input: "/", wantTop: "", wantSub: "/"},
		{input: "", wantTop: "", wantSub: "/"},
		{input: "/Photos", wantTop: "Photos", wantSub: "/"},
		{input: "/Photos/vacation/1.jpg", wantTop: "Photos", wantSub: "/vacation/1.jpg"},
		{input: "Photos/vacation", wantTop: "Photos", wantSub: "/vacation"},
		{input: "//Photos//a", wantTop: "Photos", wantSub: "/a"},
	}
	for _, tt := range tests {
		top, sub := splitPath(tt.input)
		if top != tt.wantTop || sub != tt.wantSub {
			t.Fatalf("splitPath(%q) = (%q, %q), want (%q, %q)", tt.input, top, sub, tt.wantTop, tt.wantSub)
		}
	}
}

func TestIsUnderDir(t *testing.T) {
	tests := []struct {
		target string
		base   string
		want   bool
	}{
		{target: "/base", base: "/base", want: true},
		{target: "/base/sub/file", base: "/base", want: true},
		{target: "/base2/file", base: "/base", want: false},
		{target: "/base/../other", base: "/base", want: false},
	}
	for _, tt := range tests {
		if got := isUnderDir(tt.target, tt.base); got != tt.want {
			t.Fatalf("isUnderDir(%q, %q) = %v, want %v", tt.target, tt.base, got, tt.want)
		}
	}
}

func TestVirtualFSRootListingAndStat(t *testing.T) {
	vfs, _, _ := setupTestVFS(t)
	ctx := context.Background()

	root, err := vfs.OpenFile(ctx, "/", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(/) failed: %v", err)
	}
	defer root.Close()
	rootDir, ok := root.(*virtualRootDir)
	if !ok {
		t.Fatalf("OpenFile(/) returned %T, want *virtualRootDir", root)
	}

	infos, err := root.Readdir(0)
	if err != nil {
		t.Fatalf("root Readdir(0) failed: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("root listing has %d entries, want 2", len(infos))
	}
	names := map[string]bool{}
	for _, info := range infos {
		names[info.Name()] = true
		if info.Size() < 0 || info.Mode() == 0 || info.ModTime().IsZero() || !info.IsDir() || info.Sys() != nil {
			t.Fatalf("unexpected root entry metadata: %+v", info)
		}
	}
	if !names["Docs"] || !names["Music"] {
		t.Fatalf("root listing names = %#v", names)
	}

	if _, err := root.Readdir(1); err != io.EOF {
		t.Fatalf("Readdir after end error = %v, want io.EOF", err)
	}
	if infos, err := root.Readdir(0); err != nil || len(infos) != 0 {
		t.Fatalf("Readdir(0) after end = %#v, err=%v", infos, err)
	}
	if _, err := root.Read(make([]byte, 1)); err != os.ErrInvalid {
		t.Fatalf("root Read error = %v, want os.ErrInvalid", err)
	}
	if _, err := rootDir.ReadAt(make([]byte, 1), 0); err != os.ErrInvalid {
		t.Fatalf("root ReadAt error = %v, want os.ErrInvalid", err)
	}
	if _, err := root.Seek(0, io.SeekStart); err != os.ErrInvalid {
		t.Fatalf("root Seek error = %v, want os.ErrInvalid", err)
	}
	if _, err := root.Write([]byte("x")); err != os.ErrPermission {
		t.Fatalf("root Write error = %v, want os.ErrPermission", err)
	}
	rootStat, err := root.Stat()
	if err != nil {
		t.Fatalf("root Stat failed: %v", err)
	}
	if rootStat.Name() != "/" || !rootStat.IsDir() {
		t.Fatalf("root Stat = %#v", rootStat)
	}

	if _, err := vfs.OpenFile(ctx, "/", os.O_WRONLY|os.O_CREATE, 0644); err != os.ErrPermission {
		t.Fatalf("writing root error = %v, want os.ErrPermission", err)
	}

	rootInfo, err := vfs.Stat(ctx, "/")
	if err != nil || rootInfo.Name() != "/" || !rootInfo.IsDir() {
		t.Fatalf("Stat(/) = %#v, err=%v", rootInfo, err)
	}

	folderInfo, err := vfs.Stat(ctx, "/Docs")
	if err != nil {
		t.Fatalf("Stat(/Docs) failed: %v", err)
	}
	if folderInfo.Name() != "Docs" || !folderInfo.IsDir() {
		t.Fatalf("Stat(/Docs) = %#v", folderInfo)
	}

	folderRoot, err := vfs.OpenFile(ctx, "/Docs", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(/Docs) failed: %v", err)
	}
	defer folderRoot.Close()
	folderRootInfo, err := folderRoot.Stat()
	if err != nil {
		t.Fatalf("folder root Stat failed: %v", err)
	}
	if folderRootInfo.Name() != "Docs" || !folderRootInfo.IsDir() {
		t.Fatalf("folder root Stat = %#v", folderRootInfo)
	}

	if _, err := vfs.Stat(ctx, "/Unknown"); err != os.ErrNotExist {
		t.Fatalf("Stat(unknown) error = %v, want os.ErrNotExist", err)
	}
	if _, err := vfs.OpenFile(ctx, "/Unknown", os.O_RDONLY, 0); err != os.ErrNotExist {
		t.Fatalf("OpenFile(unknown) error = %v, want os.ErrNotExist", err)
	}
}

func TestVirtualFSMissingFolderFallsBack(t *testing.T) {
	tempDir := t.TempDir()
	store, err := storage.NewManager(filepath.Join(tempDir, "config"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	ghostPath := filepath.Join(tempDir, "does-not-exist")
	if _, err := store.AddFolder("Ghost", ghostPath); err != nil {
		t.Fatalf("failed to add Ghost folder: %v", err)
	}
	vfs := NewVirtualFS(store)
	ctx := context.Background()

	info, err := vfs.Stat(ctx, "/Ghost")
	if err != nil {
		t.Fatalf("Stat(/Ghost) failed: %v", err)
	}
	if info.Name() != "Ghost" || !info.IsDir() {
		t.Fatalf("Stat(/Ghost) = %#v", info)
	}

	root, err := vfs.OpenFile(ctx, "/", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(/) failed: %v", err)
	}
	defer root.Close()
	infos, err := root.Readdir(0)
	if err != nil {
		t.Fatalf("root Readdir failed: %v", err)
	}
	if len(infos) != 1 || infos[0].Name() != "Ghost" {
		t.Fatalf("root listing = %#v", infos)
	}
}

func TestVirtualFSOperations(t *testing.T) {
	vfs, docsDir, _ := setupTestVFS(t)
	ctx := context.Background()

	if err := vfs.Mkdir(ctx, "/Docs/sub", 0755); err != nil {
		t.Fatalf("Mkdir(/Docs/sub) failed: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(docsDir, "sub")); err != nil || !fi.IsDir() {
		t.Fatalf("Mkdir did not create directory: %v", err)
	}
	if err := vfs.Mkdir(ctx, "/Docs", 0755); err != os.ErrPermission {
		t.Fatalf("Mkdir(/Docs) error = %v, want os.ErrPermission", err)
	}
	if err := vfs.Mkdir(ctx, "/", 0755); err != os.ErrPermission {
		t.Fatalf("Mkdir(/) error = %v, want os.ErrPermission", err)
	}
	if err := vfs.Mkdir(ctx, "/Unknown/sub", 0755); err != os.ErrNotExist {
		t.Fatalf("Mkdir(unknown) error = %v, want os.ErrNotExist", err)
	}

	w, err := vfs.OpenFile(ctx, "/Docs/sub/file.txt", os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("OpenFile(write) failed: %v", err)
	}
	if _, err := w.Write([]byte("hello ")); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if _, err := w.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek failed: %v", err)
	}
	if _, err := w.Write([]byte("HELLO ")); err != nil {
		t.Fatalf("second Write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(docsDir, "sub", "file.txt"))
	if err != nil {
		t.Fatalf("failed to read written file: %v", err)
	}
	if string(content) != "HELLO " {
		t.Fatalf("written content = %q, want %q", string(content), "HELLO ")
	}

	r, err := vfs.OpenFile(ctx, "/Docs/sub/file.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(read) failed: %v", err)
	}
	readBack, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if string(readBack) != "HELLO " {
		t.Fatalf("read content = %q, want %q", string(readBack), "HELLO ")
	}

	if err := vfs.Rename(ctx, "/Docs/sub/file.txt", "/Docs/sub/moved/file2.txt"); err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(docsDir, "sub", "moved", "file2.txt")); err != nil {
		t.Fatalf("renamed file not found: %v", err)
	}
	if _, err := os.Stat(filepath.Join(docsDir, "sub", "file.txt")); !os.IsNotExist(err) {
		t.Fatalf("old file still exists after rename: %v", err)
	}
	if err := vfs.Rename(ctx, "/Docs/sub/moved/file2.txt", "/Music/file2.txt"); err != os.ErrPermission {
		t.Fatalf("cross-folder Rename error = %v, want os.ErrPermission", err)
	}
	if err := vfs.Rename(ctx, "/Docs", "/Docs/x"); err != os.ErrPermission {
		t.Fatalf("root Rename error = %v, want os.ErrPermission", err)
	}
	if err := vfs.Rename(ctx, "/Unknown/a", "/Unknown/b"); err != os.ErrNotExist {
		t.Fatalf("unknown Rename error = %v, want os.ErrNotExist", err)
	}

	if err := vfs.RemoveAll(ctx, "/Docs/sub"); err != nil {
		t.Fatalf("RemoveAll failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(docsDir, "sub")); !os.IsNotExist(err) {
		t.Fatalf("RemoveAll did not remove directory: %v", err)
	}
	if err := vfs.RemoveAll(ctx, "/Docs"); err != os.ErrPermission {
		t.Fatalf("RemoveAll(/Docs) error = %v, want os.ErrPermission", err)
	}
	if err := vfs.RemoveAll(ctx, "/"); err != os.ErrPermission {
		t.Fatalf("RemoveAll(/) error = %v, want os.ErrPermission", err)
	}
	if err := vfs.RemoveAll(ctx, "/Unknown/x"); err != os.ErrNotExist {
		t.Fatalf("RemoveAll(unknown) error = %v, want os.ErrNotExist", err)
	}

	if _, err := vfs.Stat(ctx, "/Docs/no-such-file"); !os.IsNotExist(err) {
		t.Fatalf("Stat(missing) error = %v, want not-exist", err)
	}
}
