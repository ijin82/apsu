package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	SyncStatusActive      = "active"
	SyncStatusCompleted   = "completed"
	SyncStatusWarning     = "warning"
	SyncStatusFailed      = "failed"
	SyncStatusSkipped     = "skipped"
	SyncStatusInterrupted = "interrupted"

	SyncSessionStaleAfter = 2 * time.Minute
	MaxSyncSessions       = 20
)

type SyncSession struct {
	ID           string     `json:"id"`
	DeviceName   string     `json:"device_name"`
	Status       string     `json:"status"`
	Folder       string     `json:"folder,omitempty"`
	CurrentItem  string     `json:"current_item,omitempty"`
	Created      int        `json:"created"`
	Updated      int        `json:"updated"`
	Deleted      int        `json:"deleted"`
	Skipped      int        `json:"skipped"`
	Errors       int        `json:"errors"`
	TotalOps     int        `json:"total_ops"`
	ProcessedOps int        `json:"processed_ops"`
	StartedAt    time.Time  `json:"started_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	Summary      string     `json:"summary,omitempty"`
	Error        string     `json:"error,omitempty"`
}

type SyncSessionUpdate struct {
	SessionID    string  `json:"session_id"`
	Status       *string `json:"status,omitempty"`
	Folder       *string `json:"folder,omitempty"`
	CurrentItem  *string `json:"current_item,omitempty"`
	Created      *int    `json:"created,omitempty"`
	Updated      *int    `json:"updated,omitempty"`
	Deleted      *int    `json:"deleted,omitempty"`
	Skipped      *int    `json:"skipped,omitempty"`
	Errors       *int    `json:"errors,omitempty"`
	TotalOps     *int    `json:"total_ops,omitempty"`
	ProcessedOps *int    `json:"processed_ops,omitempty"`
	Summary      *string `json:"summary,omitempty"`
	Error        *string `json:"error,omitempty"`
}

type SyncSessionStartRequest struct {
	SessionID  string `json:"session_id"`
	DeviceName string `json:"device_name"`
}

type syncSessionStore struct {
	mu        sync.Mutex
	sessions  map[string]*SyncSession
	currentID string
}

func newSyncSessionStore() *syncSessionStore {
	return &syncSessionStore{sessions: make(map[string]*SyncSession)}
}

func cloneSyncSession(session *SyncSession) *SyncSession {
	if session == nil {
		return nil
	}
	copy := *session
	if session.FinishedAt != nil {
		finished := *session.FinishedAt
		copy.FinishedAt = &finished
	}
	return &copy
}

func (s *syncSessionStore) start(id, deviceName string) *SyncSession {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if id == "" {
		id = fmt.Sprintf("sync-%d", now.UnixNano())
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
	}
	s.sessions[id] = session
	s.currentID = id
	s.rotateLocked()
	return cloneSyncSession(session)
}

func (s *syncSessionStore) update(update SyncSessionUpdate) (*SyncSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[update.SessionID]
	if !ok {
		return nil, fmt.Errorf("sync session not found")
	}
	applySyncSessionUpdate(session, update)
	session.UpdatedAt = time.Now().UTC()
	return cloneSyncSession(session), nil
}

func (s *syncSessionStore) finish(update SyncSessionUpdate) (*SyncSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[update.SessionID]
	if !ok {
		return nil, fmt.Errorf("sync session not found")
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
	return cloneSyncSession(session), nil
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
		session.Created = *update.Created
	}
	if update.Updated != nil {
		session.Updated = *update.Updated
	}
	if update.Deleted != nil {
		session.Deleted = *update.Deleted
	}
	if update.Skipped != nil {
		session.Skipped = *update.Skipped
	}
	if update.Errors != nil {
		session.Errors = *update.Errors
	}
	if update.TotalOps != nil {
		session.TotalOps = *update.TotalOps
	}
	if update.ProcessedOps != nil {
		session.ProcessedOps = *update.ProcessedOps
	}
	if update.Summary != nil {
		session.Summary = *update.Summary
	}
	if update.Error != nil {
		session.Error = *update.Error
	}
}

func (s *syncSessionStore) current() *SyncSession {
	s.mu.Lock()
	defer s.mu.Unlock()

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
	}
	return cloneSyncSession(session)
}

func (s *syncSessionStore) rotateLocked() {
	if len(s.sessions) <= MaxSyncSessions {
		return
	}
	list := make([]*SyncSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		list = append(list, session)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].StartedAt.Before(list[j].StartedAt)
	})
	for len(s.sessions) > MaxSyncSessions {
		oldest := list[0]
		list = list[1:]
		if oldest.ID == s.currentID {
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

func (s *Server) handleSyncSessionStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !s.authenticateRequest(r) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid token required")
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
	session := s.syncSessions.start(request.SessionID, request.DeviceName)
	_ = json.NewEncoder(w).Encode(session)
}

func (s *Server) handleSyncSessionUpdate(w http.ResponseWriter, r *http.Request, finish bool) {
	w.Header().Set("Content-Type", "application/json")
	if !s.authenticateRequest(r) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid token required")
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
		session, err = s.syncSessions.finish(update)
	} else {
		session, err = s.syncSessions.update(update)
	}
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	_ = json.NewEncoder(w).Encode(session)
}

func (s *Server) handleSyncSessionCurrent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !s.authenticateRequest(r) {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized: valid token required")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session := s.syncSessions.current()
	if session == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(session)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
