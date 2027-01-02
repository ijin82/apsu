package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"apsu/core/internal/auth"
)

const (
	SyncStatusActive      = "active"
	SyncStatusCompleted   = "completed"
	SyncStatusWarning     = "warning"
	SyncStatusFailed      = "failed"
	SyncStatusSkipped     = "skipped"
	SyncStatusInterrupted = "interrupted"

	SyncSessionStaleAfter   = 2 * time.Minute
	MaxSyncSessions         = 20
	MaxSyncEventsPerSession = 2000
)

var (
	ErrSyncSessionNotFound  = errors.New("sync session not found")
	ErrSyncSessionExists    = errors.New("sync session already exists")
	ErrSyncSessionForbidden = errors.New("sync session belongs to another device")
	ErrSyncSessionTerminal  = errors.New("sync session is already finished")
	ErrInvalidSyncStatus    = errors.New("invalid sync session status")
)

type SyncEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Folder    string    `json:"folder,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Operation string    `json:"operation"`
	Path      string    `json:"path,omitempty"`
	Details   string    `json:"details,omitempty"`
}

type SyncSession struct {
	ID           string      `json:"id"`
	DeviceName   string      `json:"device_name"`
	Status       string      `json:"status"`
	Folder       string      `json:"folder,omitempty"`
	CurrentItem  string      `json:"current_item,omitempty"`
	Created      int         `json:"created"`
	Updated      int         `json:"updated"`
	Deleted      int         `json:"deleted"`
	Skipped      int         `json:"skipped"`
	Errors       int         `json:"errors"`
	TotalOps     int         `json:"total_ops"`
	ProcessedOps int         `json:"processed_ops"`
	StartedAt    time.Time   `json:"started_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
	FinishedAt   *time.Time  `json:"finished_at,omitempty"`
	Summary      string      `json:"summary,omitempty"`
	Error        string      `json:"error,omitempty"`
	Events       []SyncEvent `json:"events,omitempty"`
	OwnerHash    string      `json:"-"`
}

type SyncSessionUpdate struct {
	SessionID    string      `json:"session_id"`
	Status       *string     `json:"status,omitempty"`
	Folder       *string     `json:"folder,omitempty"`
	CurrentItem  *string     `json:"current_item,omitempty"`
	Created      *int        `json:"created,omitempty"`
	Updated      *int        `json:"updated,omitempty"`
	Deleted      *int        `json:"deleted,omitempty"`
	Skipped      *int        `json:"skipped,omitempty"`
	Errors       *int        `json:"errors,omitempty"`
	TotalOps     *int        `json:"total_ops,omitempty"`
	ProcessedOps *int        `json:"processed_ops,omitempty"`
	Summary      *string     `json:"summary,omitempty"`
	Error        *string     `json:"error,omitempty"`
	Events       []SyncEvent `json:"events,omitempty"`
}

type SyncSessionStartRequest struct {
	SessionID  string `json:"session_id"`
	DeviceName string `json:"device_name"`
}

type syncSessionStore struct {
	mu        sync.Mutex
	sessions  map[string]*SyncSession
	currentID string
	path      string
	loaded    bool
}

func newSyncSessionStore(path string) *syncSessionStore {
	store := newSyncSessionStoreBare(path)
	if path != "" {
		_ = store.load()
	}
	return store
}

func newSyncSessionStoreBare(path string) *syncSessionStore {
	store := &syncSessionStore{
		sessions: make(map[string]*SyncSession),
		path:     path,
	}
	return store
}

func cloneSyncSession(session *SyncSession) *SyncSession {
	if session == nil {
		return nil
	}
	cloned := *session
	if session.FinishedAt != nil {
		finished := *session.FinishedAt
		cloned.FinishedAt = &finished
	}
	if session.Events != nil {
		cloned.Events = make([]SyncEvent, len(session.Events))
		copy(cloned.Events, session.Events)
	}
	return &cloned
}

func (s *syncSessionStore) load() error {
	if s.loaded {
		return nil
	}
	if s.path == "" {
		s.loaded = true
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.loaded = true
			return nil
		}
		return err
	}
	var sessions []SyncSession
	if err := json.Unmarshal(data, &sessions); err != nil {
		return err
	}
	s.sessions = make(map[string]*SyncSession)
	now := time.Now().UTC()
	for i := range sessions {
		session := sessions[i]
		if session.Status == SyncStatusActive {
			session.Status = SyncStatusInterrupted
			session.Error = "server restarted during sync"
			session.FinishedAt = &now
			session.UpdatedAt = now
		}
		cloned := session
		s.sessions[session.ID] = &cloned
		if s.currentID == "" || session.StartedAt.After(s.sessions[s.currentID].StartedAt) {
			s.currentID = session.ID
		}
	}
	s.rotateLocked()
	s.loaded = true
	return nil
}

func (s *syncSessionStore) saveLocked() {
	if s.path == "" {
		return
	}
	list := make([]SyncSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		list = append(list, *cloneSyncSession(session))
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].StartedAt.Before(list[j].StartedAt)
	})
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		fmt.Printf("failed to encode sync history: %v\n", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		fmt.Printf("failed to create sync history directory: %v\n", err)
		return
	}
	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		fmt.Printf("failed to write sync history: %v\n", err)
		_ = os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		fmt.Printf("failed to replace sync history: %v\n", err)
		_ = os.Remove(tmpPath)
	}
}

func (s *syncSessionStore) start(id, deviceName string) *SyncSession {
	session, _ := s.startOwned(id, deviceName, "")
	return session
}

func (s *syncSessionStore) startOwned(id, deviceName, ownerHash string) (*SyncSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if id == "" {
		id = fmt.Sprintf("sync-%d", now.UnixNano())
	}
	if existing, ok := s.sessions[id]; ok {
		if existing.OwnerHash != "" && ownerHash != "" && existing.OwnerHash != ownerHash {
			return nil, ErrSyncSessionForbidden
		}
		return nil, ErrSyncSessionExists
	}
	if current, ok := s.sessions[s.currentID]; ok && current.Status == SyncStatusActive {
		current.Status = SyncStatusInterrupted
		current.Error = "superseded by a new sync session"
		current.UpdatedAt = now
		current.FinishedAt = &now
	}
	session := &SyncSession{
		ID:         id,
		DeviceName: deviceName,
		Status:     SyncStatusActive,
		StartedAt:  now,
		UpdatedAt:  now,
		OwnerHash:  ownerHash,
	}
	s.sessions[id] = session
	s.currentID = id
	s.rotateLocked()
	s.saveLocked()
	return cloneSyncSession(session), nil
}

func (s *syncSessionStore) update(update SyncSessionUpdate) (*SyncSession, error) {
	return s.updateOwned(update, "")
}

func (s *syncSessionStore) updateOwned(update SyncSessionUpdate, ownerHash string) (*SyncSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[update.SessionID]
	if !ok {
		return nil, ErrSyncSessionNotFound
	}
	if ownerHash != "" && session.OwnerHash != "" && session.OwnerHash != ownerHash {
		return nil, ErrSyncSessionForbidden
	}
	if isTerminalSyncStatus(session.Status) {
		return nil, ErrSyncSessionTerminal
	}
	if update.Status != nil {
		if !isValidSyncStatus(*update.Status) {
			return nil, ErrInvalidSyncStatus
		}
		if *update.Status != session.Status {
			return nil, fmt.Errorf("%w: update cannot change session status", ErrInvalidSyncStatus)
		}
	}
	applySyncSessionUpdate(session, update)
	session.UpdatedAt = time.Now().UTC()
	s.saveLocked()
	return cloneSyncSession(session), nil
}

func (s *syncSessionStore) finish(update SyncSessionUpdate) (*SyncSession, error) {
	return s.finishOwned(update, "")
}

func (s *syncSessionStore) finishOwned(update SyncSessionUpdate, ownerHash string) (*SyncSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[update.SessionID]
	if !ok {
		return nil, ErrSyncSessionNotFound
	}
	if ownerHash != "" && session.OwnerHash != "" && session.OwnerHash != ownerHash {
		return nil, ErrSyncSessionForbidden
	}
	if update.Status != nil && (!isValidSyncStatus(*update.Status) || *update.Status == SyncStatusActive) {
		return nil, ErrInvalidSyncStatus
	}
	if isTerminalSyncStatus(session.Status) {
		return cloneSyncSession(session), nil
	}
	applySyncSessionUpdate(session, update)
	now := time.Now().UTC()
	status := SyncStatusCompleted
	if update.Status != nil && *update.Status != "" {
		status = *update.Status
	}
	session.Status = status
	session.FinishedAt = &now
	session.UpdatedAt = now
	s.saveLocked()
	return cloneSyncSession(session), nil
}

func isValidSyncStatus(status string) bool {
	switch status {
	case SyncStatusActive, SyncStatusCompleted, SyncStatusWarning, SyncStatusFailed, SyncStatusSkipped, SyncStatusInterrupted:
		return true
	default:
		return false
	}
}

func isTerminalSyncStatus(status string) bool {
	return status != "" && status != SyncStatusActive
}

func applySyncSessionUpdate(session *SyncSession, update SyncSessionUpdate) {
	if update.Status != nil {
		session.Status = *update.Status
	}
	if update.Folder != nil {
		session.Folder = *update.Folder
	}
	if update.CurrentItem != nil {
		session.CurrentItem = *update.CurrentItem
	}
	if update.Created != nil {
		session.Created = nonNegative(*update.Created)
	}
	if update.Updated != nil {
		session.Updated = nonNegative(*update.Updated)
	}
	if update.Deleted != nil {
		session.Deleted = nonNegative(*update.Deleted)
	}
	if update.Skipped != nil {
		session.Skipped = nonNegative(*update.Skipped)
	}
	if update.Errors != nil {
		session.Errors = nonNegative(*update.Errors)
	}
	if update.TotalOps != nil {
		session.TotalOps = nonNegative(*update.TotalOps)
	}
	if update.ProcessedOps != nil {
		session.ProcessedOps = nonNegative(*update.ProcessedOps)
	}
	if update.Summary != nil {
		session.Summary = *update.Summary
	}
	if update.Error != nil {
		session.Error = *update.Error
	}
	if len(update.Events) > 0 {
		session.Events = append(session.Events, update.Events...)
		if len(session.Events) > MaxSyncEventsPerSession {
			session.Events = session.Events[len(session.Events)-MaxSyncEventsPerSession:]
		}
	}
}

func nonNegative(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func (s *syncSessionStore) current() *SyncSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentLocked()
}

func (s *syncSessionStore) currentForOwner(ownerHash string) *SyncSession {
	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.currentLocked()
	if session != nil && ownerHash != "" && session.OwnerHash != "" && session.OwnerHash != ownerHash {
		return nil
	}
	return session
}

func (s *syncSessionStore) currentLocked() *SyncSession {
	session, ok := s.sessions[s.currentID]
	if !ok {
		return nil
	}
	if session.Status == SyncStatusActive && time.Since(session.UpdatedAt) > SyncSessionStaleAfter {
		now := time.Now().UTC()
		session.Status = SyncStatusInterrupted
		session.Error = "sync session timed out"
		session.FinishedAt = &now
		session.UpdatedAt = now
		s.saveLocked()
	}
	return cloneSyncSession(session)
}

func (s *syncSessionStore) history(limit int) []SyncSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]SyncSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		list = append(list, *cloneSyncSession(session))
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].StartedAt.After(list[j].StartedAt)
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list
}

// clear removes finished sessions while preserving an active sync. It returns
// the number of removed sessions and persists the cleared history.
func (s *syncSessionStore) clear() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	removed := 0
	for id, session := range s.sessions {
		if session.Status == SyncStatusActive {
			continue
		}
		delete(s.sessions, id)
		removed++
		if s.currentID == id {
			s.currentID = ""
		}
	}
	s.saveLocked()
	return removed
}

func (s *syncSessionStore) rotateLocked() {
	for len(s.sessions) > MaxSyncSessions {
		var oldest *SyncSession
		for _, session := range s.sessions {
			if session.ID == s.currentID {
				continue
			}
			if oldest == nil || session.StartedAt.Before(oldest.StartedAt) {
				oldest = session
			}
		}
		if oldest == nil {
			break
		}
		delete(s.sessions, oldest.ID)
	}
}

func (s *Server) CurrentSyncSession() *SyncSession {
	if s.syncSessions == nil {
		return nil
	}
	return s.syncSessions.current()
}

func (s *Server) SyncHistory(limit int) []SyncSession {
	if s.syncSessions == nil {
		return []SyncSession{}
	}
	return s.syncSessions.history(limit)
}

func (s *Server) ClearSyncHistory() int {
	if s.syncSessions == nil {
		return 0
	}
	return s.syncSessions.clear()
}

func (s *Server) handleSyncSessionStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	owner, ok := s.authenticateDeviceOrError(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var request SyncSessionStartRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	request.DeviceName = auth.SanitizeDeviceName(request.DeviceName)
	session, err := s.syncSessions.startOwned(request.SessionID, request.DeviceName, owner)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrSyncSessionExists) || errors.Is(err, ErrSyncSessionForbidden) {
			status = http.StatusConflict
		}
		writeJSONError(w, status, err.Error())
		return
	}
	writeJSON(w, session)
}

func (s *Server) handleSyncSessionUpdate(w http.ResponseWriter, r *http.Request, finish bool) {
	w.Header().Set("Content-Type", "application/json")
	owner, ok := s.authenticateDeviceOrError(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var update SyncSessionUpdate
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if update.SessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "session_id is required")
		return
	}
	var session *SyncSession
	var err error
	if finish {
		session, err = s.syncSessions.finishOwned(update, owner)
	} else {
		session, err = s.syncSessions.updateOwned(update, owner)
	}
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrSyncSessionNotFound):
			status = http.StatusNotFound
		case errors.Is(err, ErrSyncSessionForbidden), errors.Is(err, ErrSyncSessionTerminal), errors.Is(err, ErrSyncSessionExists):
			status = http.StatusConflict
		case errors.Is(err, ErrInvalidSyncStatus):
			status = http.StatusBadRequest
		}
		writeJSONError(w, status, err.Error())
		return
	}
	writeJSON(w, session)
}

func (s *Server) handleSyncSessionCurrent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	owner, ok := s.authenticateDeviceOrError(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session := s.syncSessions.currentForOwner(owner)
	if session == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, session)
}

func (s *Server) handleSyncSessionHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if _, ok := s.authenticateDeviceOrError(w, r); !ok {
		return
	}
	if r.Method == http.MethodDelete {
		cleared := s.syncSessions.clear()
		writeJSON(w, map[string]int{"cleared": cleared})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, DELETE")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	limit := 10
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &limit); err != nil {
			limit = 10
		}
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > MaxSyncSessions {
		limit = MaxSyncSessions
	}
	writeJSON(w, s.syncSessions.history(limit))
}

func (s *Server) authenticateDeviceOrError(w http.ResponseWriter, r *http.Request) (string, bool) {
	owner, ok := s.authenticateDevice(r)
	if ok {
		return owner, true
	}
	if s.isRateLimited(getClientIP(r)) {
		writeJSONError(w, http.StatusTooManyRequests, "too many failed authentication attempts; rate limited")
		return "", false
	}
	writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid token required")
	return "", false
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	writeJSON(w, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Printf("failed to encode JSON response: %v\n", err)
	}
}
