package client

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func serverAddress(t *testing.T, server *httptest.Server) (string, int) {
	t.Helper()
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("failed to parse test server URL: %v", err)
	}
	host, portString, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("failed to split test server host/port: %v", err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatalf("failed to parse test server port: %v", err)
	}
	return host, port
}

func TestGetHTTPClientAndBaseURL(t *testing.T) {
	plainClient, plainURL := getHTTPClientAndBaseURL("192.0.2.10", 8484, 0, "", time.Second)
	if plainURL != "http://192.0.2.10:8484" {
		t.Fatalf("plain base URL = %q", plainURL)
	}
	if _, ok := plainClient.Transport.(*http.Transport); ok {
		t.Fatal("plain client unexpectedly uses a custom transport")
	}

	tlsClient, tlsURL := getHTTPClientAndBaseURL("192.0.2.10", 8484, 8485, "ABC", time.Second)
	if tlsURL != "https://192.0.2.10:8485" {
		t.Fatalf("TLS base URL = %q", tlsURL)
	}
	if _, ok := tlsClient.Transport.(*http.Transport); !ok {
		t.Fatal("TLS client does not use a custom transport")
	}
}

func TestPairSecure(t *testing.T) {
	var lastRequest PairRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pair" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&lastRequest); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if lastRequest.PIN == "123456" {
			_ = json.NewEncoder(w).Encode(PairResponse{
				Success:         true,
				Token:           "paired-token",
				ServerName:      "Phone",
				TLSPort:         8485,
				CertFingerprint: "FINGERPRINT",
			})
			return
		}
		_ = json.NewEncoder(w).Encode(PairResponse{Success: false, Error: "invalid PIN"})
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	token, serverName, tlsPort, fingerprint, err := PairSecure(ip, port, "123456", "Test PC")
	if err != nil {
		t.Fatalf("PairSecure() failed: %v", err)
	}
	if token != "paired-token" || serverName != "Phone" || tlsPort != 8485 || fingerprint != "FINGERPRINT" {
		t.Fatalf("pair response = token=%q name=%q tlsPort=%d fp=%q", token, serverName, tlsPort, fingerprint)
	}
	if lastRequest.DeviceName != "Test PC" {
		t.Fatalf("device name sent = %q, want %q", lastRequest.DeviceName, "Test PC")
	}

	// Empty device names fall back to the host name.
	_, _, _, _, err = PairSecure(ip, port, "123456", "")
	if err != nil {
		t.Fatalf("PairSecure() with empty device name failed: %v", err)
	}
	if strings.TrimSpace(lastRequest.DeviceName) == "" {
		t.Fatal("empty device name was not replaced by a fallback")
	}

	if _, _, _, _, err := PairSecure(ip, port, "000000", "Test PC"); err == nil || !strings.Contains(err.Error(), "invalid PIN") {
		t.Fatalf("PairSecure() wrong-PIN error = %v", err)
	}
}

func TestPairSecureResponseAndConnectionErrors(t *testing.T) {
	malformed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer malformed.Close()
	ip, port := serverAddress(t, malformed)
	if _, _, _, _, err := PairSecure(ip, port, "123456", "PC"); err == nil || !strings.Contains(err.Error(), "Failed to decode response") {
		t.Fatalf("malformed response error = %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate closed port: %v", err)
	}
	closedPort := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	if _, _, _, _, err := PairSecure("127.0.0.1", closedPort, "123456", "PC"); err == nil || !strings.Contains(err.Error(), "Connection to") {
		t.Fatalf("connection error = %v", err)
	}
}

func TestFetchServerInfoAndName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/info" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
			"name": "Phone",
			"version": "1.0",
			"port": 8484,
			"tls_port": 8485,
			"cert_fingerprint": "FP",
			"folders": [{"id":"f_1","name":"Music","path":"/storage/Music","is_sync":true}]
		}`))
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	info, err := FetchServerInfo(ip, port)
	if err != nil {
		t.Fatalf("FetchServerInfo() failed: %v", err)
	}
	if info.Name != "Phone" || info.Version != "1.0" || info.Port != 8484 || info.TLSPort != 8485 || info.CertFingerprint != "FP" {
		t.Fatalf("unexpected server info: %+v", info)
	}
	if len(info.Folders) != 1 || info.Folders[0].Name != "Music" || !info.Folders[0].IsSync {
		t.Fatalf("unexpected folders: %+v", info.Folders)
	}
	if name := FetchServerName(ip, port); name != "Phone" {
		t.Fatalf("FetchServerName() = %q, want Phone", name)
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer broken.Close()
	brokenIP, brokenPort := serverAddress(t, broken)
	if _, err := FetchServerInfo(brokenIP, brokenPort); err == nil || !strings.Contains(err.Error(), "server returned status: 500") {
		t.Fatalf("status error = %v", err)
	}
	if name := FetchServerName(brokenIP, brokenPort); name != "" {
		t.Fatalf("FetchServerName() on error = %q, want empty", name)
	}

	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer badJSON.Close()
	badIP, badPort := serverAddress(t, badJSON)
	if _, err := FetchServerInfo(badIP, badPort); err == nil {
		t.Fatal("FetchServerInfo() accepted malformed JSON")
	}
}

func TestSecureClientEndpointsUsePinnedTLS(t *testing.T) {
	activity := time.Now().UTC().Truncate(time.Second)
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"Secure Phone","version":"1.6.0","port":8484}`))
		case "/api/auth/verify":
			if r.Header.Get("Authorization") != "Bearer tls-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		case "/api/heartbeat":
			if r.Header.Get("Authorization") != "Bearer tls-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"valid":true,"last_client_activity":"` + activity.Format(time.RFC3339) + `"}`))
		case "/api/sync/session/start":
			if r.Header.Get("Authorization") != "Bearer tls-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer tlsServer.Close()

	cert := tlsServer.Certificate()
	sum := sha256.Sum256(cert.Raw)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	_, tlsPort := serverAddress(t, tlsServer)
	host := "127.0.0.1"

	info, err := FetchServerInfoSecure(host, 0, tlsPort, fingerprint)
	if err != nil || info.Name != "Secure Phone" {
		t.Fatalf("FetchServerInfoSecure() = %+v, err=%v", info, err)
	}
	if _, err := FetchServerInfoSecure(host, 0, tlsPort, strings.Repeat("A", 64)); err == nil {
		t.Fatal("FetchServerInfoSecure() accepted a mismatched fingerprint")
	}
	if !VerifyTokenSecure(host, 0, tlsPort, fingerprint, "tls-token") {
		t.Fatal("VerifyTokenSecure() rejected the pinned TLS token")
	}
	if VerifyTokenSecure(host, 0, tlsPort, strings.Repeat("A", 64), "tls-token") {
		t.Fatal("VerifyTokenSecure() accepted a mismatched fingerprint")
	}
	got, err := SendHeartbeatSecure(host, 0, tlsPort, fingerprint, "tls-token")
	if err != nil || !got.Equal(activity) {
		t.Fatalf("SendHeartbeatSecure() = %v, err=%v", got, err)
	}
	if err := StartSyncSessionSecure(host, 0, tlsPort, fingerprint, "tls-token", "session-1", "Secure Phone"); err != nil {
		t.Fatalf("StartSyncSessionSecure() failed: %v", err)
	}
	if err := StartSyncSessionSecure(host, 0, tlsPort, strings.Repeat("A", 64), "tls-token", "session-1", "Secure Phone"); err == nil {
		t.Fatal("StartSyncSessionSecure() accepted a mismatched fingerprint")
	}
}

func TestPairSecureUsesAdvertisedTLS(t *testing.T) {
	var tlsPort int
	var certFP string
	var tlsHit atomic.Bool
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pair" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		tlsHit.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(PairResponse{
			Success:         true,
			Token:           "paired-over-tls",
			ServerName:      "Secure Phone",
			TLSPort:         tlsPort,
			CertFingerprint: certFP,
		})
	}))
	defer tlsServer.Close()

	cert := tlsServer.Certificate()
	sum := sha256.Sum256(cert.Raw)
	certFP = strings.ToUpper(hex.EncodeToString(sum[:]))
	_, tlsPort = serverAddress(t, tlsServer)

	var httpPairHit atomic.Bool
	infoServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/pair" {
			httpPairHit.Store(true)
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		if r.URL.Path != "/api/info" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ServerInfo{
			Name:            "Secure Phone",
			Version:         "1.6.0",
			Port:            8484,
			TLSPort:         tlsPort,
			CertFingerprint: certFP,
		})
	}))
	defer infoServer.Close()
	httpHost, httpPort := serverAddress(t, infoServer)

	token, name, gotTLSPort, gotFP, err := PairSecure(httpHost, httpPort, "123456", "Test PC")
	if err != nil {
		t.Fatalf("PairSecure() failed: %v", err)
	}
	if token != "paired-over-tls" || name != "Secure Phone" || gotTLSPort != tlsPort || gotFP != certFP {
		t.Fatalf("PairSecure() = token=%q name=%q tlsPort=%d fp=%q", token, name, gotTLSPort, gotFP)
	}
	if !tlsHit.Load() || httpPairHit.Load() {
		t.Fatalf("pair transport = tlsHit=%v httpPairHit=%v", tlsHit.Load(), httpPairHit.Load())
	}
}

func TestNewSecureHTTPClientFingerprintPinning(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	cert := server.Certificate()
	sum := sha256.Sum256(cert.Raw)
	fingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))
	colons := make([]string, 0, 32)
	for i := 0; i < len(fingerprint); i += 2 {
		colons = append(colons, fingerprint[i:i+2])
	}
	fingerprintWithColons := strings.Join(colons, ":")

	resp, err := NewSecureHTTPClient(fingerprint, time.Second).Get(server.URL)
	if err != nil {
		t.Fatalf("matching fingerprint request failed: %v", err)
	}
	resp.Body.Close()

	resp, err = NewSecureHTTPClient(fingerprintWithColons, time.Second).Get(server.URL)
	if err != nil {
		t.Fatalf("colon-separated fingerprint request failed: %v", err)
	}
	resp.Body.Close()

	if _, err := NewSecureHTTPClient("", time.Second).Get(server.URL); err == nil ||
		!strings.Contains(err.Error(), "pinned certificate fingerprint is required") {
		t.Fatalf("empty fingerprint error = %v", err)
	}

	if _, err := NewSecureHTTPClient(strings.Repeat("A", 64), time.Second).Get(server.URL); err == nil || !strings.Contains(err.Error(), "certificate fingerprint mismatch") {
		t.Fatalf("mismatched fingerprint error = %v", err)
	}

	transport := NewSecureHTTPClient(fingerprint, time.Second).Transport.(*http.Transport)
	if err := transport.TLSClientConfig.VerifyPeerCertificate(nil, nil); err == nil || !strings.Contains(err.Error(), "no certificate presented") {
		t.Fatalf("missing certificate error = %v", err)
	}
}

func TestListRemoteTreeSecure(t *testing.T) {
	const multistatus = `<?xml version="1.0"?>
<multistatus>
  <response><href>/Music/</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>
  <response><href>/Music/file1.txt</href><propstat><prop><resourcetype/><getcontentlength>5</getcontentlength><getlastmodified>Wed, 21 Oct 2015 07:28:00 GMT</getlastmodified></prop><status>HTTP/1.1 200 OK</status></propstat></response>
  <response><href>/Music/Sub%20Dir/</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>
  <response><href>/Music/Sub%20Dir/file2.txt</href><propstat><prop><resourcetype/><getcontentlength>7</getcontentlength></prop><status>HTTP/1.1 200 OK</status></propstat></response>
  <response><href>/Other/ignored.txt</href><propstat><prop><resourcetype/><getcontentlength>1</getcontentlength></prop><status>HTTP/1.1 200 OK</status></propstat></response>
</multistatus>`

	var lastMethod, lastPath, lastAuth, lastDepth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.Path
		lastAuth = r.Header.Get("Authorization")
		lastDepth = r.Header.Get("Depth")
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(multistatus))
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	tree, err := ListRemoteTreeSecure(ip, port, 0, "", "token", "Music")
	if err != nil {
		t.Fatalf("ListRemoteTreeSecure() failed: %v", err)
	}
	if lastMethod != "PROPFIND" || lastPath != "/Music/" || lastAuth != "Bearer token" || lastDepth != "infinity" {
		t.Fatalf("request = method=%q path=%q auth=%q depth=%q", lastMethod, lastPath, lastAuth, lastDepth)
	}
	if len(tree) != 3 {
		t.Fatalf("tree has %d entries, want 3: %#v", len(tree), tree)
	}
	if info, ok := tree["file1.txt"]; !ok || info.IsDir || info.Size != 5 || info.ModTime.Year() != 2015 {
		t.Fatalf("file1.txt = %#v", info)
	}
	if info, ok := tree["Sub Dir"]; !ok || !info.IsDir {
		t.Fatalf("Sub Dir = %#v", info)
	}
	if info, ok := tree["Sub Dir/file2.txt"]; !ok || info.IsDir || info.Size != 7 {
		t.Fatalf("Sub Dir/file2.txt = %#v", info)
	}
	if _, ok := tree["ignored.txt"]; ok {
		t.Fatal("file from another folder was included")
	}

	// A non-TLS server uses the same parsing path.
	tree, err = ListRemoteTreeSecure(ip, port, 0, "", "token", "Music")
	if err != nil || len(tree) != 3 {
		t.Fatalf("ListRemoteTreeSecure() plaintext = len=%d err=%v", len(tree), err)
	}

	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer notFound.Close()
	nfIP, nfPort := serverAddress(t, notFound)
	if _, err := ListRemoteTreeSecure(nfIP, nfPort, 0, "", "token", "Music"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("404 error = %v, want os.ErrNotExist", err)
	}

	failure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failure.Close()
	fIP, fPort := serverAddress(t, failure)
	if _, err := ListRemoteTreeSecure(fIP, fPort, 0, "", "token", "Music"); err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("500 error = %v", err)
	}

	badXML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte("not xml"))
	}))
	defer badXML.Close()
	bIP, bPort := serverAddress(t, badXML)
	if _, err := ListRemoteTreeSecure(bIP, bPort, 0, "", "token", "Music"); err == nil || !strings.Contains(err.Error(), "failed to parse WebDAV XML") {
		t.Fatalf("invalid XML error = %v", err)
	}
}

func TestUploadRemoteFile(t *testing.T) {
	var lastMethod, lastPath, lastAuth, lastContentType string
	var lastBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.EscapedPath()
		lastAuth = r.Header.Get("Authorization")
		lastContentType = r.Header.Get("Content-Type")
		lastBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	localPath := filepath.Join(t.TempDir(), "local file.txt")
	if err := os.WriteFile(localPath, []byte("upload content"), 0644); err != nil {
		t.Fatalf("failed to write local file: %v", err)
	}
	if err := UploadFileSecure(ip, port, 0, "", "token", "/Music/My File.txt", localPath); err != nil {
		t.Fatalf("UploadFileSecure() failed: %v", err)
	}
	if lastMethod != http.MethodPut || lastPath != "/Music/My%20File.txt" || lastAuth != "Bearer token" || lastContentType != "application/octet-stream" {
		t.Fatalf("upload request = method=%q path=%q auth=%q content-type=%q", lastMethod, lastPath, lastAuth, lastContentType)
	}
	if string(lastBody) != "upload content" {
		t.Fatalf("uploaded body = %q", string(lastBody))
	}

	if err := UploadFileSecure(ip, port, 0, "", "token", "/Music/simple.txt", localPath); err != nil {
		t.Fatalf("UploadFileSecure() plaintext failed: %v", err)
	}
	if err := UploadFileSecure(ip, port, 0, "", "token", "/Music/file.txt", filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Fatal("UploadFileSecure() succeeded for a missing local file")
	}

	failure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failure.Close()
	fIP, fPort := serverAddress(t, failure)
	if err := UploadFileSecure(fIP, fPort, 0, "", "token", "/Music/file.txt", localPath); err == nil || !strings.Contains(err.Error(), "PUT /Music/file.txt failed: status 500") {
		t.Fatalf("PUT failure error = %v", err)
	}
}

func TestDeleteAndMkcolRemote(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.EscapedPath())
		switch r.URL.EscapedPath() {
		case "/Music/delete%20me.txt":
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		case "/Music/new%20dir":
			if r.Method == "MKCOL" {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		case "/Music/exists":
			if r.Method == "MKCOL" {
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		case "/Music/missing.txt":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	if err := DeleteRemoteSecure(ip, port, 0, "", "token", "/Music/delete me.txt"); err != nil {
		t.Fatalf("DeleteRemoteSecure() failed: %v", err)
	}
	if err := DeleteRemoteSecure(ip, port, 0, "", "token", "/Music/missing.txt"); err != nil {
		t.Fatalf("DeleteRemoteSecure() 404 should be idempotent: %v", err)
	}
	if err := DeleteRemoteSecure(ip, port, 0, "", "token", "/Music/fail.txt"); err == nil || !strings.Contains(err.Error(), "DELETE /Music/fail.txt failed: status 500") {
		t.Fatalf("DELETE failure error = %v", err)
	}

	if err := MkcolRemoteSecure(ip, port, 0, "", "token", "/Music/new dir"); err != nil {
		t.Fatalf("MkcolRemoteSecure() failed: %v", err)
	}
	if err := MkcolRemoteSecure(ip, port, 0, "", "token", "/Music/exists"); err != nil {
		t.Fatalf("MkcolRemoteSecure() 405 should be treated as existing: %v", err)
	}
	if err := MkcolRemoteSecure(ip, port, 0, "", "token", "/Music/fail"); err == nil || !strings.Contains(err.Error(), "MKCOL /Music/fail failed: status 500") {
		t.Fatalf("MKCOL failure error = %v", err)
	}
	if len(requests) < 6 {
		t.Fatalf("expected all remote operations to reach the server, got %v", requests)
	}
}

func TestVerifyTokenFallbackStatusHandling(t *testing.T) {
	tests := []struct {
		name     string
		verify   int
		propfind int
		get      int
		want     bool
	}{
		{name: "propfind succeeds", verify: 500, propfind: 207, get: 500, want: true},
		{name: "get fallback succeeds", verify: 500, propfind: 500, get: 200, want: true},
		{name: "propfind 404 falls back to get", verify: 500, propfind: 404, get: 200, want: true},
		{name: "propfind unauthorized stops", verify: 500, propfind: 401, get: 200, want: false},
		{name: "server errors fail", verify: 500, propfind: 500, get: 500, want: false},
		{name: "verify success", verify: 200, propfind: 500, get: 500, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/auth/verify":
					w.WriteHeader(tt.verify)
				case "/":
					if r.Method == "PROPFIND" {
						w.WriteHeader(tt.propfind)
					} else {
						w.WriteHeader(tt.get)
					}
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			ip, port := serverAddress(t, server)
			if got := VerifyToken(ip, port, "token"); got != tt.want {
				t.Fatalf("VerifyToken() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSendHeartbeat(t *testing.T) {
	activity := time.Now().UTC().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/heartbeat" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"valid":true,"last_client_activity":"` + activity.Format(time.RFC3339) + `","server_time":"` + time.Now().UTC().Format(time.RFC3339) + `"}`))
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	got, err := SendHeartbeat(ip, port, "token")
	if err != nil {
		t.Fatalf("SendHeartbeat() failed: %v", err)
	}
	if !got.Equal(activity) {
		t.Fatalf("SendHeartbeat() = %v, want %v", got, activity)
	}
	if _, err := SendHeartbeat(ip, port, "bad-token"); err == nil || !strings.Contains(err.Error(), "status 401") {
		t.Fatalf("unauthorized heartbeat error = %v", err)
	}
	if _, err := SendHeartbeat("", port, "token"); err == nil {
		t.Fatal("SendHeartbeat() accepted an empty IP")
	}
	if _, err := SendHeartbeat(ip, port, ""); err == nil {
		t.Fatal("SendHeartbeat() accepted an empty token")
	}

	malformed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"valid":true,"last_client_activity":"not-a-time"}`))
	}))
	defer malformed.Close()
	mIP, mPort := serverAddress(t, malformed)
	if _, err := SendHeartbeat(mIP, mPort, "token"); err == nil || !strings.Contains(err.Error(), "invalid heartbeat timestamp") {
		t.Fatalf("malformed heartbeat error = %v", err)
	}
}

func TestSyncSessionStartUpdateFinishRequests(t *testing.T) {
	type requestRecord struct {
		method string
		path   string
		auth   string
		body   map[string]interface{}
	}
	var requests []requestRecord
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		requests = append(requests, requestRecord{
			method: r.Method,
			path:   r.URL.Path,
			auth:   r.Header.Get("Authorization"),
			body:   body,
		})
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	ip, port := serverAddress(t, server)

	if err := StartSyncSessionSecure(ip, port, 0, "", "token", "session-1", "Phone"); err != nil {
		t.Fatalf("StartSyncSessionSecure() failed: %v", err)
	}
	status := "warning"
	created := 2
	update := SyncSessionUpdate{SessionID: "session-1", Status: &status, Created: &created}
	if err := UpdateSyncSession(ip, port, "token", update); err != nil {
		t.Fatalf("UpdateSyncSession() failed: %v", err)
	}
	if err := FinishSyncSessionSecure(ip, port, 0, "", "token", SyncSessionUpdate{SessionID: "session-1"}); err != nil {
		t.Fatalf("FinishSyncSessionSecure() failed: %v", err)
	}

	wantPaths := []string{"/api/sync/session/start", "/api/sync/session/update", "/api/sync/session/finish"}
	if len(requests) != len(wantPaths) {
		t.Fatalf("sync session requests = %d, want %d", len(requests), len(wantPaths))
	}
	for i, want := range wantPaths {
		got := requests[i]
		if got.method != http.MethodPost || got.path != want || got.auth != "Bearer token" {
			t.Fatalf("request %d = method=%q path=%q auth=%q", i, got.method, got.path, got.auth)
		}
		if got.body["session_id"] != "session-1" {
			t.Fatalf("request %d session_id = %v", i, got.body["session_id"])
		}
	}
	if requests[0].body["device_name"] != "Phone" {
		t.Fatalf("start device_name = %v", requests[0].body["device_name"])
	}
	if requests[1].body["status"] != "warning" || requests[1].body["created"] != float64(2) {
		t.Fatalf("update body = %v", requests[1].body)
	}
}
