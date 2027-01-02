package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"apsu/core/internal/auth"
	"apsu/core/internal/storage"
	"apsu/core/internal/version"
	"golang.org/x/net/webdav"
)

type Server struct {
	mu              sync.RWMutex
	store           *storage.Manager
	pairingMgr      *auth.PairingManager
	httpServer      *http.Server
	tlsServer       *http.Server
	listener        net.Listener
	tlsListener     net.Listener
	running         bool
	boundPort       int
	boundTLSPort    int
	certFingerprint string
	tlsError        string
	discoveryError  string

	tlsStateChangeHandler func()

	activityMu         sync.Mutex
	lastClientActivity time.Time

	syncSessions *syncSessionStore

	rateMu     sync.Mutex
	failedAuth map[string][]time.Time
	failedPair map[string][]time.Time
}

const ClientConnectedWindow = 15 * time.Second

// Status is the runtime status exposed to the Android UI through JNI.
type Status struct {
	Running            bool   `json:"running"`
	Port               int    `json:"port"`
	TLSPort            int    `json:"tls_port,omitempty"`
	CertFingerprint    string `json:"cert_fingerprint,omitempty"`
	LastClientActivity string `json:"last_client_activity,omitempty"`
	ClientConnected    bool   `json:"client_connected"`
	TLSError           string `json:"tls_error,omitempty"`
	DiscoveryError     string `json:"discovery_error,omitempty"`
}

type PairRequest struct {
	PIN        string `json:"pin"`
	DeviceName string `json:"device_name"`
}

type PairResponse struct {
	Success         bool   `json:"success"`
	Token           string `json:"token,omitempty"`
	ServerName      string `json:"server_name,omitempty"`
	TLSPort         int    `json:"tls_port,omitempty"`
	CertFingerprint string `json:"cert_fingerprint,omitempty"`
	Error           string `json:"error,omitempty"`
}

func NewServer(store *storage.Manager, pairingMgr *auth.PairingManager) *Server {
	return &Server{
		store:        store,
		pairingMgr:   pairingMgr,
		syncSessions: newSyncSessionStoreBare(filepath.Join(store.ConfigDir(), "sync_history.json")),
		failedAuth:   make(map[string][]time.Time),
		failedPair:   make(map[string][]time.Time),
	}
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("server already running")
	}
	if err := s.syncSessions.load(); err != nil {
		return fmt.Errorf("failed to load sync history: %w", err)
	}
	s.tlsError = ""
	s.boundTLSPort = 0
	s.certFingerprint = ""
	s.tlsServer = nil
	s.tlsListener = nil

	cfg := s.store.GetConfig()
	addr := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	s.listener = ln
	s.boundPort = ln.Addr().(*net.TCPAddr).Port

	// Ensure self-signed TLS certificate and private key exist for secure transfer
	configDir := s.store.ConfigDir()
	certPath := filepath.Join(configDir, "server.crt")
	keyPath := filepath.Join(configDir, "server.key")
	fp, err := EnsureTLSCertificate(certPath, keyPath, []string{cfg.ServerName}, GetLocalIPs())
	if err != nil {
		s.tlsError = fmt.Sprintf("failed to prepare TLS certificate: %v", err)
	} else {
		s.certFingerprint = fp
		tlsAddr := fmt.Sprintf("0.0.0.0:%d", s.boundPort+1)
		tlsLn, tlsErr := net.Listen("tcp", tlsAddr)
		if tlsErr != nil {
			tlsLn, tlsErr = net.Listen("tcp", "0.0.0.0:0")
		}
		if tlsErr == nil {
			s.tlsListener = tlsLn
			s.boundTLSPort = tlsLn.Addr().(*net.TCPAddr).Port
		} else {
			s.certFingerprint = ""
			s.tlsError = fmt.Sprintf("failed to listen for TLS: %v", tlsErr)
		}
	}

	vfs := NewVirtualFS(s.store)
	davHandler := &webdav.Handler{
		Prefix:     "",
		FileSystem: vfs,
		LockSystem: webdav.NewMemLS(),
		Logger: func(r *http.Request, err error) {
			if err != nil {
				fmt.Printf("[WebDAV Error] %s %s: %v\n", r.Method, r.URL.Path, err)
			}
		},
	}

	mux := http.NewServeMux()

	// API endpoints
	mux.HandleFunc("/api/info", s.handleInfo)
	mux.HandleFunc("/api/auth/verify", s.handleAuthVerify)
	mux.HandleFunc("/api/heartbeat", s.handleHeartbeat)
	mux.HandleFunc("/api/sync/upload/", func(w http.ResponseWriter, r *http.Request) {
		s.handleSyncUpload(vfs, davHandler.LockSystem, w, r)
	})
	mux.HandleFunc("/api/sync/session/start", s.handleSyncSessionStart)
	mux.HandleFunc("/api/sync/session/update", func(w http.ResponseWriter, r *http.Request) {
		s.handleSyncSessionUpdate(w, r, false)
	})
	mux.HandleFunc("/api/sync/session/finish", func(w http.ResponseWriter, r *http.Request) {
		s.handleSyncSessionUpdate(w, r, true)
	})
	mux.HandleFunc("/api/sync/session/current", s.handleSyncSessionCurrent)
	mux.HandleFunc("/api/sync/session/history", s.handleSyncSessionHistory)
	mux.HandleFunc("/api/pair", s.handlePair)
	mux.HandleFunc("/api/folders", s.handleFoldersAPI)

	// WebDAV with Auth check
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.handleWebDAV(davHandler, w, r)
	})

	s.httpServer = &http.Server{
		Handler:           mux,
		ReadTimeout:       1 * time.Hour,
		WriteTimeout:      1 * time.Hour,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	s.running = true
	httpServer := s.httpServer

	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.mu.Lock()
			if s.httpServer == httpServer {
				s.running = false
			}
			s.mu.Unlock()
		}
	}()

	if s.tlsListener != nil {
		tlsServer := &http.Server{
			Handler:           mux,
			ReadTimeout:       1 * time.Hour,
			WriteTimeout:      1 * time.Hour,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    1 << 20,
		}
		s.tlsServer = tlsServer
		tlsListener := s.tlsListener
		go func() {
			if err := tlsServer.ServeTLS(tlsListener, certPath, keyPath); err != nil && err != http.ErrServerClosed {
				s.handleTLSFailure(tlsServer, err)
			}
		}()
	}

	return nil
}

func (s *Server) Stop() error {
	s.mu.Lock()
	if s.httpServer == nil && s.tlsServer == nil {
		s.mu.Unlock()
		return s.flushStore()
	}
	httpServer := s.httpServer
	tlsServer := s.tlsServer
	s.running = false
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var firstErr error
	if tlsServer != nil {
		if err := tlsServer.Shutdown(ctx); err != nil {
			firstErr = err
		}
	}

	err := httpServer.Shutdown(ctx)
	if firstErr != nil && err == nil {
		err = firstErr
	}

	s.mu.Lock()
	if s.httpServer == httpServer {
		s.httpServer = nil
		s.listener = nil
	}
	if s.tlsServer == tlsServer {
		s.tlsServer = nil
		s.tlsListener = nil
		s.boundTLSPort = 0
		s.certFingerprint = ""
		s.tlsError = ""
	}
	s.discoveryError = ""
	s.mu.Unlock()
	if flushErr := s.flushStore(); err == nil && flushErr != nil {
		err = flushErr
	}
	return err
}

func (s *Server) flushStore() error {
	if s.store == nil {
		return nil
	}
	return s.store.Flush()
}

func (s *Server) handleTLSFailure(server *http.Server, err error) {
	s.mu.Lock()
	if s.tlsServer != server {
		s.mu.Unlock()
		return
	}
	s.tlsServer = nil
	s.tlsListener = nil
	s.boundTLSPort = 0
	s.certFingerprint = ""
	s.tlsError = fmt.Sprintf("TLS listener failed: %v", err)
	handler := s.tlsStateChangeHandler
	s.mu.Unlock()

	fmt.Printf("Apsu TLS error: %v\n", err)
	if handler != nil {
		handler()
	}
}

func (s *Server) SetTLSStateChangeHandler(handler func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tlsStateChangeHandler = handler
}

func (s *Server) SetDiscoveryError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.discoveryError = ""
		return
	}
	s.discoveryError = err.Error()
}

func (s *Server) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

func (s *Server) Port() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.boundPort
}

func (s *Server) TLSPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.boundTLSPort
}

func (s *Server) CertFingerprint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.certFingerprint
}

func (s *Server) Status() Status {
	s.mu.RLock()
	running := s.running
	port := s.boundPort
	tlsPort := s.boundTLSPort
	fingerprint := s.certFingerprint
	tlsError := s.tlsError
	discoveryError := s.discoveryError
	s.mu.RUnlock()

	last := s.lastClientActivityTime()
	status := Status{
		Running:         running,
		Port:            port,
		TLSPort:         tlsPort,
		CertFingerprint: fingerprint,
		TLSError:        tlsError,
		DiscoveryError:  discoveryError,
	}
	if !last.IsZero() {
		status.LastClientActivity = last.UTC().Format(time.RFC3339)
		status.ClientConnected = clientConnected(last, time.Now())
	}
	return status
}

func (s *Server) lastClientActivityTime() time.Time {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	return s.lastClientActivity
}

func (s *Server) touchClientActivity() {
	s.activityMu.Lock()
	s.lastClientActivity = time.Now()
	s.activityMu.Unlock()
}

func clientConnected(last, now time.Time) bool {
	return !last.IsZero() && now.Sub(last) <= ClientConnectedWindow
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.TLS == nil && s.TLSPort() > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Upgrade", "TLS/1.2")
		w.WriteHeader(http.StatusUpgradeRequired)
		writeJSON(w, PairResponse{
			Success: false,
			Error:   "pairing requires TLS",
		})
		return
	}

	ip := getClientIP(r)
	if s.isPairRateLimited(ip) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		writeJSON(w, PairResponse{
			Success: false,
			Error:   "too many pairing attempts from this IP; please wait 1 minute",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var req PairRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, PairResponse{Success: false, Error: "invalid JSON"})
		return
	}

	token, err := s.pairingMgr.ValidatePINAndPair(req.PIN, req.DeviceName)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		s.recordFailedPair(ip)
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, PairResponse{Success: false, Error: err.Error()})
		return
	}

	cfg := s.store.GetConfig()
	writeJSON(w, PairResponse{
		Success:         true,
		Token:           token,
		ServerName:      cfg.ServerName,
		TLSPort:         s.TLSPort(),
		CertFingerprint: s.CertFingerprint(),
	})
}

func getClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// pruneRateLimitMap removes entries older than 2 minutes and evicts excess entries
func pruneRateLimitMap(m map[string][]time.Time, maxEntries int) {
	cutoff := time.Now().Add(-2 * time.Minute)
	for ip, list := range m {
		var active []time.Time
		for _, t := range list {
			if t.After(cutoff) {
				active = append(active, t)
			}
		}
		if len(active) == 0 {
			delete(m, ip)
		} else {
			m[ip] = active
		}
	}
	if len(m) > maxEntries {
		// Evict entries if over capacity
		for k := range m {
			delete(m, k)
			if len(m) <= maxEntries {
				break
			}
		}
	}
}

func (s *Server) isPairRateLimited(ip string) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	attempts, exists := s.failedPair[ip]
	if !exists {
		return false
	}

	cutoff := time.Now().Add(-1 * time.Minute)
	var recent []time.Time
	for _, t := range attempts {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	s.failedPair[ip] = recent

	// More than 5 failed PIN pairing attempts from this IP within 1 minute
	return len(recent) >= 5
}

func (s *Server) recordFailedPair(ip string) {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	pruneRateLimitMap(s.failedPair, 500)
	s.failedPair[ip] = append(s.failedPair[ip], time.Now())
}

func (s *Server) isRateLimited(ip string) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	attempts, exists := s.failedAuth[ip]
	if !exists {
		return false
	}

	cutoff := time.Now().Add(-1 * time.Minute)
	var recent []time.Time
	for _, t := range attempts {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	s.failedAuth[ip] = recent

	// More than 20 failed authentication attempts within 1 minute
	return len(recent) >= 20
}

func (s *Server) recordFailedAuth(ip string) {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	pruneRateLimitMap(s.failedAuth, 500)
	s.failedAuth[ip] = append(s.failedAuth[ip], time.Now())
}

func (s *Server) authenticateRequest(r *http.Request) bool {
	_, ok := s.authenticateDevice(r)
	return ok
}

// authenticateDevice returns the stable hash of the authenticated device token.
// It is used to scope sync sessions to the client that started them.
func (s *Server) authenticateDevice(r *http.Request) (string, bool) {
	ip := getClientIP(r)

	var providedToken string
	hasCreds := false

	if _, pass, ok := r.BasicAuth(); ok && pass != "" {
		hasCreds = true
		providedToken = pass
	} else {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			hasCreds = true
			providedToken = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		}
	}

	if hasCreds {
		if providedToken != "" && s.pairingMgr.IsTokenValid(providedToken) {
			s.touchClientActivity()
			return storage.HashToken(providedToken), true
		}
		// Invalid credentials explicitly supplied: record failed attempt towards rate limit
		s.recordFailedAuth(ip)
		return "", false
	}

	// No credentials supplied (challenge probe or anonymous ping): do not count as failed auth
	return "", false
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost && r.Method != http.MethodOptions {
		w.Header().Set("Allow", "POST, OPTIONS")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.authenticateRequest(r) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{
			"valid": false,
			"error": "invalid or expired token",
		})
		return
	}

	last := s.lastClientActivityTime()
	writeJSON(w, map[string]interface{}{
		"valid":                true,
		"last_client_activity": last.UTC().Format(time.RFC3339),
		"server_time":          time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	ip := getClientIP(r)

	w.Header().Set("Content-Type", "application/json")
	if s.authenticateRequest(r) {
		w.WriteHeader(http.StatusOK)
		writeJSON(w, map[string]interface{}{
			"valid":       true,
			"server_name": s.store.GetConfig().ServerName,
		})
		return
	}

	if s.isRateLimited(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		writeJSON(w, map[string]interface{}{
			"valid": false,
			"error": "too many failed authentication attempts; rate limited",
		})
		return
	}

	w.WriteHeader(http.StatusUnauthorized)
	writeJSON(w, map[string]interface{}{
		"valid": false,
		"error": "invalid or expired token",
	})
}

func (s *Server) handleWebDAV(handler *webdav.Handler, w http.ResponseWriter, r *http.Request) {
	// WebDAV protocol headers required by GVfs / Nautilus
	w.Header().Set("DAV", "1, 2")
	w.Header().Set("MS-Author-Via", "DAV")
	w.Header().Set("Allow", "OPTIONS, GET, HEAD, POST, PUT, DELETE, TRACE, PROPFIND, PROPPATCH, MKCOL, COPY, MOVE, LOCK, UNLOCK")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	ip := getClientIP(r)

	if s.authenticateRequest(r) {
		handler.ServeHTTP(w, r)
		return
	}

	if s.isRateLimited(ip) {
		http.Error(w, "Too many failed authentication attempts; rate limited", http.StatusTooManyRequests)
		return
	}

	// Unauthorized
	w.Header().Set("WWW-Authenticate", `Basic realm="Apsu"`)
	http.Error(w, "Unauthorized: Pairing required", http.StatusUnauthorized)
}

type PublicFolderInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	IsSync bool   `json:"is_sync,omitempty"`
}

type InfoResponse struct {
	Name            string             `json:"name"`
	Version         string             `json:"version"`
	Port            int                `json:"port"`
	TLSPort         int                `json:"tls_port,omitempty"`
	CertFingerprint string             `json:"cert_fingerprint,omitempty"`
	Folders         []PublicFolderInfo `json:"folders"`
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.GetConfig()
	w.Header().Set("Content-Type", "application/json")
	pubFolders := make([]PublicFolderInfo, len(cfg.Folders))
	for i, f := range cfg.Folders {
		pubFolders[i] = PublicFolderInfo{
			ID:     f.ID,
			Name:   f.Name,
			IsSync: f.IsSync,
		}
	}
	writeJSON(w, InfoResponse{
		Name:            cfg.ServerName,
		Version:         version.Version,
		Port:            s.Port(),
		TLSPort:         s.TLSPort(),
		CertFingerprint: s.CertFingerprint(),
		Folders:         pubFolders,
	})
}

func (s *Server) handleFoldersAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !s.authenticateRequest(r) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]string{"error": "unauthorized: valid token required"})
		return
	}

	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]string{"error": "remote folder modification is disabled for security; manage folders locally on device"})
		return
	}

	cfg := s.store.GetConfig()
	pubFolders := make([]PublicFolderInfo, len(cfg.Folders))
	for i, f := range cfg.Folders {
		pubFolders[i] = PublicFolderInfo{
			ID:     f.ID,
			Name:   f.Name,
			IsSync: f.IsSync,
		}
	}
	writeJSON(w, pubFolders)
}

// GetLocalIPs returns non-loopback IPv4 addresses, prioritizing Wi-Fi
func GetLocalIPs() []string {
	var wifiIPs []string
	var otherIPs []string

	ifaces, err := net.Interfaces()
	if err != nil {
		return wifiIPs
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		isWiFi := strings.HasPrefix(iface.Name, "wlan") || strings.HasPrefix(iface.Name, "wl")

		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
				ipStr := ip.String()
				if isWiFi {
					wifiIPs = append(wifiIPs, ipStr)
				} else {
					otherIPs = append(otherIPs, ipStr)
				}
			}
		}
	}

	return append(wifiIPs, otherIPs...)
}
