package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServerAuthModesAndAnonymousProbes(t *testing.T) {
	_, pairingMgr, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	client := &http.Client{}

	pin, _ := pairingMgr.GeneratePIN()
	token, err := pairingMgr.ValidatePINAndPair(pin, "Auth-Modes-PC")
	if err != nil {
		t.Fatalf("pairing failed: %v", err)
	}

	// Basic auth is accepted in addition to Bearer auth.
	verifyReq, err := http.NewRequest(http.MethodGet, baseURL+"/api/auth/verify", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	verifyReq.SetBasicAuth("apsu", token)
	verifyResp, err := client.Do(verifyReq)
	if err != nil {
		t.Fatalf("Basic-auth verify request failed: %v", err)
	}
	verifyResp.Body.Close()
	if verifyResp.StatusCode != http.StatusOK {
		t.Fatalf("Basic-auth verify status = %d, want 200", verifyResp.StatusCode)
	}

	// Anonymous probes (no credentials) must not count toward failed-auth limits.
	for i := 0; i < 25; i++ {
		req, err := http.NewRequest(http.MethodGet, baseURL+"/api/auth/verify", nil)
		if err != nil {
			t.Fatalf("failed to create anonymous request: %v", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("anonymous request %d failed: %v", i, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("anonymous request %d status = %d, want 401", i, resp.StatusCode)
		}
	}

	// A single invalid token must still be a normal 401, not a rate-limit 429.
	badReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/auth/verify", nil)
	badReq.Header.Set("Authorization", "Bearer invalid-token-after-probes")
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatalf("invalid-token request failed: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid-token status = %d, want 401", badResp.StatusCode)
	}

	// WebDAV OPTIONS is an unauthenticated capability probe and must succeed.
	optionsReq, err := http.NewRequest(http.MethodOptions, baseURL+"/Docs/hello.txt", nil)
	if err != nil {
		t.Fatalf("failed to create OPTIONS request: %v", err)
	}
	optionsResp, err := client.Do(optionsReq)
	if err != nil {
		t.Fatalf("OPTIONS request failed: %v", err)
	}
	optionsResp.Body.Close()
	if optionsResp.StatusCode != http.StatusOK {
		t.Fatalf("OPTIONS status = %d, want 200", optionsResp.StatusCode)
	}
	if got := optionsResp.Header.Get("DAV"); got != "1, 2" {
		t.Fatalf("DAV header = %q, want %q", got, "1, 2")
	}
	if got := optionsResp.Header.Get("Allow"); !strings.Contains(got, "PROPFIND") {
		t.Fatalf("Allow header = %q, want PROPFIND", got)
	}
}

func TestServerPairEndpointValidation(t *testing.T) {
	_, pairingMgr, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	pairClient, tlsBaseURL := tlsTestClient(srv)

	methodResp, err := pairClient.Get(tlsBaseURL + "/api/pair")
	if err != nil {
		t.Fatalf("GET /api/pair failed: %v", err)
	}
	methodResp.Body.Close()
	if methodResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/pair status = %d, want 405", methodResp.StatusCode)
	}

	invalidResp, err := pairClient.Post(tlsBaseURL+"/api/pair", "application/json", bytes.NewReader([]byte("{")))
	if err != nil {
		t.Fatalf("invalid JSON pair request failed: %v", err)
	}
	var invalidPair PairResponse
	if err := json.NewDecoder(invalidResp.Body).Decode(&invalidPair); err != nil {
		t.Fatalf("failed to decode invalid-JSON response: %v", err)
	}
	invalidResp.Body.Close()
	if invalidResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid JSON pair status = %d, want 400", invalidResp.StatusCode)
	}
	if invalidPair.Success || !strings.Contains(invalidPair.Error, "invalid JSON") {
		t.Fatalf("invalid JSON pair response = %+v", invalidPair)
	}

	pin, _ := pairingMgr.GeneratePIN()
	wrongPIN := "000000"
	if pin == wrongPIN {
		wrongPIN = "111111"
	}
	body, _ := json.Marshal(PairRequest{PIN: wrongPIN, DeviceName: "Attacker"})
	wrongResp, err := pairClient.Post(tlsBaseURL+"/api/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("wrong PIN pair request failed: %v", err)
	}
	var wrongPair PairResponse
	if err := json.NewDecoder(wrongResp.Body).Decode(&wrongPair); err != nil {
		t.Fatalf("failed to decode wrong-PIN response: %v", err)
	}
	wrongResp.Body.Close()
	if wrongResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong PIN pair status = %d, want 401", wrongResp.StatusCode)
	}
	if wrongPair.Success || wrongPair.Token != "" || !strings.Contains(wrongPair.Error, "invalid PIN") {
		t.Fatalf("wrong PIN pair response = %+v", wrongPair)
	}
}

func TestPairRejectsPlaintextWhenTLSExists(t *testing.T) {
	_, pairingMgr, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	pin, _ := pairingMgr.GeneratePIN()
	body, _ := json.Marshal(PairRequest{PIN: pin, DeviceName: "Plaintext-PC"})
	resp, err := http.Post(baseURL+"/api/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("plaintext pair request failed: %v", err)
	}
	var rejected PairResponse
	if err := json.NewDecoder(resp.Body).Decode(&rejected); err != nil {
		t.Fatalf("failed to decode plaintext pair response: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUpgradeRequired || rejected.Success ||
		!strings.Contains(rejected.Error, "TLS") {
		t.Fatalf("plaintext pair response = status=%d payload=%+v", resp.StatusCode, rejected)
	}

	pairClient, tlsBaseURL := tlsTestClient(srv)
	tlsResp, err := pairClient.Post(tlsBaseURL+"/api/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("TLS pair request failed: %v", err)
	}
	var paired PairResponse
	if err := json.NewDecoder(tlsResp.Body).Decode(&paired); err != nil {
		t.Fatalf("failed to decode TLS pair response: %v", err)
	}
	tlsResp.Body.Close()
	if tlsResp.StatusCode != http.StatusOK || !paired.Success || paired.Token == "" {
		t.Fatalf("TLS pair response = status=%d payload=%+v", tlsResp.StatusCode, paired)
	}
}

func TestServerInfoAndFoldersMetadata(t *testing.T) {
	store, pairingMgr, srv, _, _ := setupTestEnv(t)
	syncPath := filepath.Join(t.TempDir(), "MusicSync")
	if err := os.MkdirAll(syncPath, 0755); err != nil {
		t.Fatalf("failed to create sync folder: %v", err)
	}
	if _, err := store.AddFolderSync("MusicSync", syncPath, true); err != nil {
		t.Fatalf("failed to add sync folder: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	client := &http.Client{}

	infoResp, err := client.Get(baseURL + "/api/info")
	if err != nil {
		t.Fatalf("GET /api/info failed: %v", err)
	}
	var info InfoResponse
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("failed to decode /api/info: %v", err)
	}
	infoResp.Body.Close()
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/info status = %d, want 200", infoResp.StatusCode)
	}
	if info.Name != "Test Phone" || info.Version != "1.6.0" || info.Port != srv.Port() {
		t.Fatalf("unexpected info response: %+v", info)
	}
	if info.TLSPort <= 0 || info.CertFingerprint == "" {
		t.Fatalf("expected TLS metadata, got port=%d fingerprint=%q", info.TLSPort, info.CertFingerprint)
	}

	foundSync := false
	for _, folder := range info.Folders {
		if folder.Name == "MusicSync" {
			foundSync = true
			if !folder.IsSync {
				t.Fatalf("MusicSync folder is missing is_sync=true: %+v", folder)
			}
		}
	}
	if !foundSync {
		t.Fatalf("MusicSync folder not found in /api/info: %+v", info.Folders)
	}

	pin, _ := pairingMgr.GeneratePIN()
	token, err := pairingMgr.ValidatePINAndPair(pin, "Metadata-PC")
	if err != nil {
		t.Fatalf("pairing failed: %v", err)
	}
	foldersReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/folders", nil)
	foldersReq.Header.Set("Authorization", "Bearer "+token)
	foldersResp, err := client.Do(foldersReq)
	if err != nil {
		t.Fatalf("GET /api/folders failed: %v", err)
	}
	var folders []PublicFolderInfo
	if err := json.NewDecoder(foldersResp.Body).Decode(&folders); err != nil {
		t.Fatalf("failed to decode /api/folders: %v", err)
	}
	foldersResp.Body.Close()
	if foldersResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/folders status = %d, want 200", foldersResp.StatusCode)
	}
	foundSync = false
	for _, folder := range folders {
		if folder.Name == "MusicSync" {
			foundSync = true
			if !folder.IsSync {
				t.Fatalf("MusicSync folder is missing is_sync=true in /api/folders: %+v", folder)
			}
		}
	}
	if !foundSync {
		t.Fatalf("MusicSync folder not found in /api/folders: %+v", folders)
	}
}

func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       string
	}{
		{name: "ipv4", remoteAddr: "127.0.0.1:1234", want: "127.0.0.1"},
		{name: "ipv6", remoteAddr: "[::1]:8080", want: "::1"},
		{name: "malformed", remoteAddr: "not-an-address", want: "not-an-address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{RemoteAddr: tt.remoteAddr}
			if got := getClientIP(req); got != tt.want {
				t.Fatalf("getClientIP(%q) = %q, want %q", tt.remoteAddr, got, tt.want)
			}
		})
	}
}

func TestPruneRateLimitMap(t *testing.T) {
	now := time.Now()
	entries := map[string][]time.Time{
		"fresh": {now.Add(-30 * time.Second)},
		"mixed": {now.Add(-3 * time.Minute), now.Add(-15 * time.Second)},
		"stale": {now.Add(-3 * time.Minute)},
	}
	pruneRateLimitMap(entries, 10)

	if _, ok := entries["stale"]; ok {
		t.Fatal("stale entry was not removed")
	}
	if len(entries["mixed"]) != 1 {
		t.Fatalf("mixed entry has %d timestamps, want 1", len(entries["mixed"]))
	}
	if _, ok := entries["fresh"]; !ok {
		t.Fatal("fresh entry was removed")
	}

	overCapacity := map[string][]time.Time{
		"a": {now},
		"b": {now},
		"c": {now},
	}
	pruneRateLimitMap(overCapacity, 2)
	if len(overCapacity) > 2 {
		t.Fatalf("map has %d entries after pruning, want at most 2", len(overCapacity))
	}
}

func TestGetLocalIPsReturnsOnlyNonLoopbackIPv4(t *testing.T) {
	for _, ip := range GetLocalIPs() {
		parsed := net.ParseIP(ip)
		if parsed == nil || parsed.To4() == nil {
			t.Fatalf("GetLocalIPs() returned non-IPv4 address %q", ip)
		}
		if parsed.IsLoopback() {
			t.Fatalf("GetLocalIPs() returned loopback address %q", ip)
		}
	}
}

func TestClientConnected(t *testing.T) {
	now := time.Now()
	if clientConnected(time.Time{}, now) {
		t.Fatal("zero activity must not be connected")
	}
	if !clientConnected(now.Add(-5*time.Second), now) {
		t.Fatal("recent activity must be connected")
	}
	if clientConnected(now.Add(-ClientConnectedWindow-time.Second), now) {
		t.Fatal("stale activity must not be connected")
	}
}

func TestStatusReportsDiscoveryError(t *testing.T) {
	_, _, srv, _, _ := setupTestEnv(t)
	srv.SetDiscoveryError(errors.New("mdns unavailable"))
	if got := srv.Status().DiscoveryError; got != "mdns unavailable" {
		t.Fatalf("Status().DiscoveryError = %q", got)
	}
	srv.SetDiscoveryError(nil)
	if got := srv.Status().DiscoveryError; got != "" {
		t.Fatalf("Status().DiscoveryError after clear = %q", got)
	}
}

func TestHeartbeatRejectsUnsupportedMethod(t *testing.T) {
	_, _, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()
	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	resp, err := http.Get(baseURL + "/api/heartbeat")
	if err != nil {
		t.Fatalf("GET /api/heartbeat failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/heartbeat status = %d, want 405", resp.StatusCode)
	}
}

func TestSyncEndpointsRespectAuthRateLimit(t *testing.T) {
	_, _, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()
	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	client := &http.Client{}
	for i := 0; i < 20; i++ {
		req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/auth/verify", nil)
		req.Header.Set("Authorization", "Bearer invalid-token")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("failed auth request %d: %v", i, err)
		}
		resp.Body.Close()
	}
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/sync/session/start", strings.NewReader(`{"session_id":"rate-limited"}`))
	req.Header.Set("Authorization", "Bearer invalid-token")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("rate-limited sync request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("rate-limited sync start status = %d, want 429", resp.StatusCode)
	}
}

func TestServerHeartbeatAndStatus(t *testing.T) {
	_, pairingMgr, srv, _, _ := setupTestEnv(t)
	if err := srv.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}
	defer srv.Stop()

	baseURL := "http://127.0.0.1:" + httpPortString(srv.Port())
	client := &http.Client{}

	unauth, err := client.Post(baseURL+"/api/heartbeat", "application/json", nil)
	if err != nil {
		t.Fatalf("unauthenticated heartbeat failed: %v", err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated heartbeat status = %d, want 401", unauth.StatusCode)
	}

	pin, _ := pairingMgr.GeneratePIN()
	token, err := pairingMgr.ValidatePINAndPair(pin, "Heartbeat-PC")
	if err != nil {
		t.Fatalf("pairing failed: %v", err)
	}
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/heartbeat", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("heartbeat failed: %v", err)
	}
	var payload struct {
		Valid              bool   `json:"valid"`
		LastClientActivity string `json:"last_client_activity"`
		ServerTime         string `json:"server_time"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("failed to decode heartbeat: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !payload.Valid || payload.LastClientActivity == "" || payload.ServerTime == "" {
		t.Fatalf("heartbeat response = status=%d payload=%+v", resp.StatusCode, payload)
	}
	last, err := time.Parse(time.RFC3339, payload.LastClientActivity)
	if err != nil {
		t.Fatalf("invalid last_client_activity: %v", err)
	}
	if time.Since(last) > 5*time.Second {
		t.Fatalf("last client activity is stale: %v", last)
	}

	status := srv.Status()
	if !status.Running || status.Port != srv.Port() || status.TLSPort <= 0 || status.CertFingerprint == "" {
		t.Fatalf("unexpected server status: %+v", status)
	}
	if !status.ClientConnected || status.LastClientActivity == "" {
		t.Fatalf("heartbeat was not reflected in server status: %+v", status)
	}

	badReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/heartbeat", nil)
	badReq.Header.Set("Authorization", "Bearer invalid-token")
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatalf("invalid heartbeat failed: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid heartbeat status = %d, want 401", badResp.StatusCode)
	}
}
