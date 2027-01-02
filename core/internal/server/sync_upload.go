package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"golang.org/x/net/webdav"
)

const syncUploadPrefix = "/api/sync/upload"

func (s *Server) handleSyncUpload(vfs *VirtualFS, locks webdav.LockSystem, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authenticateRequest(r) {
		http.Error(w, "pairing required", http.StatusUnauthorized)
		return
	}
	if r.ContentLength < 0 {
		http.Error(w, "content length required", http.StatusLengthRequired)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, syncUploadPrefix)
	top, sub := splitPath(name)
	if top == "" || sub == "/" || name != "/"+top+sub {
		http.Error(w, "invalid upload target", http.StatusBadRequest)
		return
	}
	folder, ok := vfs.findFolder(top)
	if !ok || !folder.IsSync {
		http.Error(w, "sync folder not found", http.StatusNotFound)
		return
	}
	root, err := os.OpenRoot(folder.Path)
	if err != nil {
		http.Error(w, "sync folder unavailable", http.StatusConflict)
		return
	}
	defer root.Close()
	parent, err := root.OpenRoot("." + path.Dir(sub))
	if err != nil {
		http.Error(w, "upload parent unavailable", http.StatusConflict)
		return
	}
	defer parent.Close()

	now := time.Now()
	lock, err := locks.Create(now, webdav.LockDetails{Root: "/" + folder.Name + sub, Duration: -1, ZeroDepth: true})
	if err != nil {
		http.Error(w, "upload target locked", webdav.StatusLocked)
		return
	}
	defer locks.Unlock(time.Now(), lock)
	if err := replaceSyncFile(r.Context(), parent, path.Base(sub), r.Body, r.ContentLength); err != nil {
		http.Error(w, "could not complete atomic upload", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// replaceSyncFile keeps all operations relative to the pinned receiving directory.
// The target is never removed separately from publishing the complete new file.
func replaceSyncFile(ctx context.Context, dir *os.Root, name string, body io.Reader, length int64) error {
	checkTarget := func() error {
		fi, err := dir.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err == nil && !fi.Mode().IsRegular() {
			return os.ErrInvalid
		}
		return err
	}
	if err := checkTarget(); err != nil {
		return err
	}
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	staged := ".apsu-stage-" + hex.EncodeToString(suffix[:])
	tmp, err := dir.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(staged)
	n, copyErr := io.Copy(tmp, body)
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if n != length {
		return io.ErrUnexpectedEOF
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkTarget(); err != nil {
		return err
	}
	return dir.Rename(staged, name)
}
