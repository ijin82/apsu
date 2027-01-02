package dbus

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"apsu/cli/internal/discovery"
	"apsu/cli/internal/keyring"
	"apsu/cli/internal/mount"
	apsusync "apsu/cli/internal/sync"
)

type fakeMounter struct {
	mountErr       error
	unmountErr     error
	openErr        error
	isMounted      bool
	isMountedErr   error
	mountCalls     int
	unmountCalls   int
	openCalls      int
	lastMountIP    string
	lastMountPort  int
	lastMountToken string
}

func (f *fakeMounter) Mount(ip string, port int, token string) error {
	f.mountCalls++
	f.lastMountIP = ip
	f.lastMountPort = port
	f.lastMountToken = token
	return f.mountErr
}

func (f *fakeMounter) Unmount(ip string, port int) error {
	f.unmountCalls++
	return f.unmountErr
}

func (f *fakeMounter) IsMounted(ip string, port int) (bool, error) {
	return f.isMounted, f.isMountedErr
}

func (f *fakeMounter) OpenInFileManager(ip string, port int) error {
	f.openCalls++
	return f.openErr
}

func newTestDaemon(t *testing.T, mounter mount.Mounter) *DaemonService {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return &DaemonService{
		mounter:         mounter,
		devices:         make(map[string]DeviceStatus),
		syncingDevices:  make(map[string]bool),
		manualUnmounted: make(map[string]bool),
		offlineFailures: make(map[string]int),
		nextProbe:       make(map[string]time.Time),
		lastSeen:        make(map[string]time.Time),
		stopChan:        make(chan struct{}),
	}
}

func testServerAddress(t *testing.T, server *httptest.Server) (string, int) {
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

func TestDaemonGetDevicesJSON(t *testing.T) {
	d := newTestDaemon(t, &fakeMounter{})
	d.phoneFound = true
	d.phoneName = "Phone"
	d.phoneIP = "192.0.2.1"
	d.phonePort = 8484
	d.isMounted = true
	d.devices["192.0.2.1"] = DeviceStatus{Name: "Phone", IP: "192.0.2.1", Port: 8484, IsOnline: true, IsMounted: true, IsPaired: true}
	d.devices["192.0.2.2"] = DeviceStatus{Name: "Tablet", IP: "192.0.2.2", Port: 8484, IsOnline: false}

	raw, dbusErr := d.GetDevicesJSON()
	if dbusErr != nil {
		t.Fatalf("GetDevicesJSON() failed: %v", dbusErr)
	}
	var list []DeviceStatus
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatalf("GetDevicesJSON() returned invalid JSON: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("GetDevicesJSON() returned %d devices, want 2", len(list))
	}

	empty := newTestDaemon(t, &fakeMounter{})
	if raw, _ := empty.GetDevicesJSON(); raw != "[]" {
		t.Fatalf("GetDevicesJSON() with no devices = %q, want []", raw)
	}
}

func TestDaemonSetSyncFolderMappingsValidation(t *testing.T) {
	d := newTestDaemon(t, &fakeMounter{})

	if ok, err := d.SetSyncFolderMappings("Phone", "{"); ok || err == nil {
		t.Fatalf("SetSyncFolderMappings() accepted invalid JSON: ok=%v err=%v", ok, err)
	}
	if ok, err := d.SetSyncFolderMappings("", "{}"); ok || err == nil {
		t.Fatalf("SetSyncFolderMappings() accepted an empty device name: ok=%v err=%v", ok, err)
	}
	if ok, err := d.SetSyncFolderMappings("Phone", `{"Music":"/new","Notes":"/notes"}`); !ok || err != nil {
		t.Fatalf("SetSyncFolderMappings() failed: ok=%v err=%v", ok, err)
	}
	mappings := keyring.GetSyncMappings("Phone")
	if mappings["Music"] != "/new" || mappings["Notes"] != "/notes" {
		t.Fatalf("stored mappings = %#v", mappings)
	}
}

func TestDaemonUnmountDevice(t *testing.T) {
	mounter := &fakeMounter{}
	d := newTestDaemon(t, mounter)
	d.phoneIP = "192.0.2.1"
	d.phonePort = 8484
	d.phoneName = "Phone"
	d.isMounted = true
	d.devices["192.0.2.1"] = DeviceStatus{Name: "Phone", IP: "192.0.2.1", Port: 8484, IsMounted: true}

	ok, message, dbusErr := d.Unmount()
	if !ok || message != "Unmounted successfully" || dbusErr != nil {
		t.Fatalf("Unmount() = ok=%v message=%q err=%v", ok, message, dbusErr)
	}
	if mounter.unmountCalls != 1 {
		t.Fatalf("unmount calls = %d, want 1", mounter.unmountCalls)
	}
	if !d.manualUnmounted["192.0.2.1"] || d.isMounted || d.devices["192.0.2.1"].IsMounted {
		t.Fatalf("unmount state was not updated: manual=%v isMounted=%v dev=%+v", d.manualUnmounted, d.isMounted, d.devices["192.0.2.1"])
	}

	mounter.unmountErr = errors.New("unmount failed")
	ok, message, dbusErr = d.UnmountDevice("", "192.0.2.1", 8484)
	if ok || !strings.Contains(message, "unmount failed") || dbusErr != nil {
		t.Fatalf("UnmountDevice() error = ok=%v message=%q err=%v", ok, message, dbusErr)
	}

	empty := newTestDaemon(t, &fakeMounter{})
	if ok, message, _ := empty.UnmountDevice("", "", 0); ok || !strings.Contains(message, "No device") {
		t.Fatalf("UnmountDevice() with no device = ok=%v message=%q", ok, message)
	}
}

func TestDaemonMountDevice(t *testing.T) {
	mounter := &fakeMounter{}
	d := newTestDaemon(t, mounter)

	if ok, message, dbusErr := d.MountDevice("", "", 0); ok || !strings.Contains(message, "Device not found") || dbusErr != nil {
		t.Fatalf("MountDevice() with no device = ok=%v message=%q err=%v", ok, message, dbusErr)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/verify" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	const deviceName = "FakeMountPhone"
	if err := keyring.SaveConfig(keyring.Config{
		PairedDevices: map[string]keyring.DeviceInfo{
			deviceName: {Name: deviceName, IP: ip, Port: port, Token: "mount-token"},
		},
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	d.phoneIP = ip
	d.phonePort = port
	d.phoneName = deviceName
	d.devices[ip] = DeviceStatus{Name: deviceName, IP: ip, Port: port}

	ok, message, dbusErr := d.MountDevice(deviceName, ip, port)
	if !ok || message != "Mounted successfully" || dbusErr != nil {
		t.Fatalf("MountDevice() = ok=%v message=%q err=%v", ok, message, dbusErr)
	}
	if mounter.mountCalls != 1 || mounter.lastMountIP != ip || mounter.lastMountPort != port || mounter.lastMountToken != "mount-token" {
		t.Fatalf("mounter call = calls=%d ip=%q port=%d token=%q", mounter.mountCalls, mounter.lastMountIP, mounter.lastMountPort, mounter.lastMountToken)
	}
	if !d.isMounted || !d.devices[ip].IsMounted {
		t.Fatalf("mounted state not updated: isMounted=%v device=%+v", d.isMounted, d.devices[ip])
	}

	mounter.mountErr = errors.New("mount failed")
	if ok, message, _ := d.MountDevice(deviceName, ip, port); ok || !strings.Contains(message, "mount failed") {
		t.Fatalf("MountDevice() failure = ok=%v message=%q", ok, message)
	}
}

func TestDaemonOpenInFileManager(t *testing.T) {
	mounter := &fakeMounter{}
	d := newTestDaemon(t, mounter)

	if ok, dbusErr := d.OpenDeviceInFileManager("", "", 0); ok || dbusErr == nil {
		t.Fatalf("OpenDeviceInFileManager() with no device = ok=%v err=%v", ok, dbusErr)
	}

	d.phoneIP = "192.0.2.1"
	d.phonePort = 8484
	if ok, dbusErr := d.OpenDeviceInFileManager("", "192.0.2.1", 8484); !ok || dbusErr != nil {
		t.Fatalf("OpenDeviceInFileManager() = ok=%v err=%v", ok, dbusErr)
	}
	if mounter.openCalls != 1 {
		t.Fatalf("open calls = %d, want 1", mounter.openCalls)
	}

	mounter.openErr = errors.New("open failed")
	if ok, dbusErr := d.OpenDeviceInFileManager("", "192.0.2.1", 8484); ok || dbusErr == nil {
		t.Fatalf("OpenDeviceInFileManager() failure = ok=%v err=%v", ok, dbusErr)
	}
}

func TestDaemonGetSyncFolders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/info" {
			_, _ = w.Write([]byte(`{"name":"SyncPhone","folders":[
				{"id":"1","name":"Music","is_sync":true},
				{"id":"2","name":"Docs","is_sync":false}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	if err := keyring.SetSyncMapping("SyncPhone", "Music", "/tmp/music"); err != nil {
		t.Fatalf("SetSyncMapping() failed: %v", err)
	}
	raw, dbusErr := d.GetSyncFolders("SyncPhone", ip, port)
	if dbusErr != nil {
		t.Fatalf("GetSyncFolders() failed: %v", dbusErr)
	}
	var list []SyncFolderMappingDTO
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatalf("GetSyncFolders() returned invalid JSON: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Music" || list[0].LocalPath != "/tmp/music" {
		t.Fatalf("GetSyncFolders() = %+v", list)
	}

	empty := newTestDaemon(t, &fakeMounter{})
	if raw, _ := empty.GetSyncFolders("", "", 0); raw != "[]" {
		t.Fatalf("GetSyncFolders() with no device = %q, want []", raw)
	}
}

func TestDaemonClearSyncHistory(t *testing.T) {
	d := newTestDaemon(t, &fakeMounter{})
	logPath, err := apsusync.GetLogPath()
	if err != nil {
		t.Fatalf("GetLogPath() failed: %v", err)
	}
	logger, err := apsusync.NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "a.txt", "1 byte")
	if err := logger.EndSession("SUCCESS", "done"); err != nil {
		t.Fatalf("EndSession() failed: %v", err)
	}

	raw, dbusErr := d.GetSyncHistory(10)
	if dbusErr != nil || raw == "[]" {
		t.Fatalf("GetSyncHistory() before clear = %q, err=%v", raw, dbusErr)
	}
	ok, dbusErr := d.ClearSyncHistory()
	if !ok || dbusErr != nil {
		t.Fatalf("ClearSyncHistory() = ok=%v err=%v", ok, dbusErr)
	}
	raw, dbusErr = d.GetSyncHistory(10)
	if dbusErr != nil || raw != "[]" {
		t.Fatalf("GetSyncHistory() after clear = %q, err=%v", raw, dbusErr)
	}
}

func TestDaemonGetProtectedSyncPaths(t *testing.T) {
	d := newTestDaemon(t, &fakeMounter{})
	raw, dbusErr := d.GetProtectedSyncPaths()
	if dbusErr != nil {
		t.Fatalf("GetProtectedSyncPaths() failed: %v", dbusErr)
	}
	var policy apsusync.ProtectedSyncPathPolicy
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		t.Fatalf("GetProtectedSyncPaths() returned invalid JSON: %v", err)
	}
	if len(policy.SystemRoots) == 0 || len(policy.ExactPaths) == 0 || len(policy.SensitiveHomePaths) == 0 {
		t.Fatalf("incomplete protected-path policy: %+v", policy)
	}
	if policy.HomeDir == "" || policy.HomeParent != "/home" {
		t.Fatalf("protected-path home metadata = %+v", policy)
	}
	foundEtc := false
	for _, root := range policy.SystemRoots {
		if root == "/etc" {
			foundEtc = true
			break
		}
	}
	if !foundEtc {
		t.Fatalf("protected-path policy is missing /etc: %+v", policy)
	}
}

func TestDaemonSyncDeviceValidation(t *testing.T) {
	d := newTestDaemon(t, &fakeMounter{})
	if ok, _, message, dbusErr := d.SyncDevice("", "", 0, false); ok || message != "No device found to sync" || dbusErr != nil {
		t.Fatalf("SyncDevice() with no device = ok=%v message=%q err=%v", ok, message, dbusErr)
	}

	d.phoneIP = "192.0.2.1"
	d.phonePort = 8484
	d.phoneName = "SyncPhone"
	d.devices["192.0.2.1"] = DeviceStatus{Name: "SyncPhone", IP: "192.0.2.1", Port: 8484}
	d.syncingDevices["SyncPhone"] = true
	if ok, _, message, dbusErr := d.SyncDevice("SyncPhone", "", 0, false); ok || !strings.Contains(message, "already in progress") || dbusErr != nil {
		t.Fatalf("duplicate SyncDevice() = ok=%v message=%q err=%v", ok, message, dbusErr)
	}
}

func TestDaemonSyncDeviceRunsInBackground(t *testing.T) {
	var starts, finishes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/info":
			_, _ = w.Write([]byte(`{"name":"Phone","folders":[]}`))
		case "/api/sync/session/start":
			starts.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case "/api/sync/session/finish":
			finishes.Add(1)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	if err := keyring.SaveConfig(keyring.Config{
		PairedDevices: map[string]keyring.DeviceInfo{
			"Phone": {Name: "Phone", IP: ip, Port: port, Token: "token"},
		},
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	d.devices[ip] = DeviceStatus{Name: "Phone", IP: ip, Port: port, IsOnline: true, IsPaired: true}

	ok, message, errorMsg, dbusErr := d.SyncDevice("Phone", ip, port, false)
	if !ok || message != "Sync started" || errorMsg != "" || dbusErr != nil {
		t.Fatalf("SyncDevice() = ok=%v message=%q error=%q dbusErr=%v", ok, message, errorMsg, dbusErr)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		d.mu.RLock()
		syncing := d.syncingDevices["Phone"]
		d.mu.RUnlock()
		if !syncing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background sync did not finish in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if starts.Load() != 1 || finishes.Load() != 1 {
		t.Fatalf("sync session requests = starts:%d finishes:%d", starts.Load(), finishes.Load())
	}
}

func TestDaemonPairFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/pair" {
			_, _ = w.Write([]byte(`{"success":false,"error":"invalid PIN"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	ok, name, message, dbusErr := d.Pair("000000", ip, port)
	if ok || name != "" || message != "Pairing failed: invalid PIN" || dbusErr != nil {
		t.Fatalf("Pair() failure = ok=%v name=%q message=%q err=%v", ok, name, message, dbusErr)
	}
}

func TestPairDoesNotBlockDeviceStatusPolling(t *testing.T) {
	requestStarted := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/info":
			select {
			case <-requestStarted:
			default:
				close(requestStarted)
			}
			time.Sleep(500 * time.Millisecond)
			_, _ = w.Write([]byte(`{"name":"SlowPhone","folders":[]}`))
		case "/api/pair":
			_, _ = w.Write([]byte(`{"success":true,"token":"token","server_name":"SlowPhone"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	type pairOutcome struct {
		ok      bool
		name    string
		message string
		errMsg  string
	}
	result := make(chan pairOutcome, 1)
	go func() {
		ok, name, message, dbusErr := d.Pair("123456", ip, port)
		errMsg := ""
		if dbusErr != nil {
			errMsg = dbusErr.Error()
		}
		result <- pairOutcome{ok: ok, name: name, message: message, errMsg: errMsg}
	}()
	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Pair() did not start its network request")
	}

	start := time.Now()
	if _, dbusErr := d.GetDevicesJSON(); dbusErr != nil {
		t.Fatalf("GetDevicesJSON() failed: %v", dbusErr)
	}
	if elapsed := time.Since(start); elapsed > 250*time.Millisecond {
		t.Fatalf("GetDevicesJSON() blocked for %v while Pair() was waiting on the network", elapsed)
	}
	outcome := <-result
	if !outcome.ok || outcome.name != "SlowPhone" || outcome.errMsg != "" {
		t.Fatalf("Pair() = ok=%v name=%q message=%q error=%q", outcome.ok, outcome.name, outcome.message, outcome.errMsg)
	}
}

func TestDaemonStopUnmountsMountedDevices(t *testing.T) {
	mounter := &fakeMounter{}
	d := newTestDaemon(t, mounter)
	d.devices["192.0.2.1"] = DeviceStatus{Name: "Mounted", IP: "192.0.2.1", Port: 8484, IsMounted: true}
	d.devices["192.0.2.2"] = DeviceStatus{Name: "Unmounted", IP: "192.0.2.2", Port: 8484, IsMounted: false}
	d.Stop()
	if mounter.unmountCalls != 1 {
		t.Fatalf("Stop() unmount calls = %d, want 1", mounter.unmountCalls)
	}
}

func TestConnectionState(t *testing.T) {
	now := time.Now()
	if got := connectionState(true, true, time.Time{}); got != "connected" {
		t.Fatalf("connectionState(online, paired) = %q", got)
	}
	if got := connectionState(true, false, time.Time{}); got != "pairing_required" {
		t.Fatalf("connectionState(online, unpaired) = %q", got)
	}
	if got := connectionState(false, true, now); got != "disconnected" {
		t.Fatalf("connectionState(offline, seen) = %q", got)
	}
	if got := connectionState(false, false, time.Time{}); got != "unknown" {
		t.Fatalf("connectionState(offline, unseen) = %q", got)
	}
}

func TestDaemonVerifyAndTouchHeartbeat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/heartbeat" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"valid":true,"last_client_activity":"2026-01-02T03:04:05Z"}`))
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	if !d.verifyAndTouch(ip, port, 0, "", "token") {
		t.Fatal("verifyAndTouch() failed on a valid heartbeat")
	}
	if _, ok := d.lastSeen[ip]; !ok {
		t.Fatal("verifyAndTouch() did not record last seen")
	}
}

func TestProbeBackoffIsMonotonicAndCapped(t *testing.T) {
	previous := time.Duration(0)
	for failures := 1; failures <= 10; failures++ {
		delay := probeBackoff(failures)
		if delay < previous {
			t.Fatalf("probeBackoff(%d) = %v, decreased from %v", failures, delay, previous)
		}
		previous = delay
	}
	if got := probeBackoff(10); got != time.Minute {
		t.Fatalf("probeBackoff(10) = %v, want %v", got, time.Minute)
	}
}

func TestCheckStatusBacksOffOfflineDeviceProbes(t *testing.T) {
	originalScan, originalScanMDNS := discoveryScan, discoveryScanMDNS
	t.Cleanup(func() {
		discoveryScan = originalScan
		discoveryScanMDNS = originalScanMDNS
	})
	discoveryScan = func(time.Duration) ([]discovery.DiscoveredDevice, error) { return nil, nil }
	discoveryScanMDNS = func(time.Duration) ([]discovery.DiscoveredDevice, error) { return nil, nil }

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)

	d := newTestDaemon(t, &fakeMounter{})
	if err := keyring.SaveConfig(keyring.Config{
		PairedDevices: map[string]keyring.DeviceInfo{
			"Offline Phone": {Name: "Offline Phone", IP: ip, Port: port, Token: "token"},
		},
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}

	d.checkStatus(true)
	first := requests.Load()
	if first == 0 {
		t.Fatal("checkStatus() did not probe the offline device")
	}
	d.checkStatus(false)
	if got := requests.Load(); got != first {
		t.Fatalf("checkStatus() probed the offline device again during backoff: %d -> %d requests", first, got)
	}
}

func TestCheckStatusAutoMountAndManualUnmount(t *testing.T) {
	originalScan, originalScanMDNS := discoveryScan, discoveryScanMDNS
	t.Cleanup(func() {
		discoveryScan = originalScan
		discoveryScanMDNS = originalScanMDNS
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/info":
			_, _ = w.Write([]byte(`{"name":"Phone","folders":[]}`))
		case "/api/heartbeat":
			_, _ = w.Write([]byte(`{"valid":true,"last_client_activity":"2027-01-02T03:04:05Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ip, port := testServerAddress(t, server)
	discoveryScan = func(time.Duration) ([]discovery.DiscoveredDevice, error) {
		return []discovery.DiscoveredDevice{{Name: "Phone", IP: ip, Port: port}}, nil
	}
	discoveryScanMDNS = discoveryScan

	config := keyring.Config{
		LastServerName: "Phone",
		LastServerIP:   ip,
		LastServerPort: port,
		PairedDevices: map[string]keyring.DeviceInfo{
			"Phone": {Name: "Phone", IP: ip, Port: port, Token: "token"},
		},
	}

	t.Run("auto-mounts discovered paired device", func(t *testing.T) {
		mounter := &fakeMounter{}
		d := newTestDaemon(t, mounter)
		if err := keyring.SaveConfig(config); err != nil {
			t.Fatalf("SaveConfig() failed: %v", err)
		}
		d.checkStatus(true)
		if mounter.mountCalls != 1 {
			t.Fatalf("mount calls = %d, want 1", mounter.mountCalls)
		}
		if !d.devices[ip].IsMounted {
			t.Fatalf("device after auto-mount = %+v", d.devices[ip])
		}
	})

	t.Run("manual unmount suppresses auto-mount", func(t *testing.T) {
		mounter := &fakeMounter{}
		d := newTestDaemon(t, mounter)
		if err := keyring.SaveConfig(config); err != nil {
			t.Fatalf("SaveConfig() failed: %v", err)
		}
		d.manualUnmounted[ip] = true
		d.checkStatus(true)
		if mounter.mountCalls != 0 {
			t.Fatalf("mount calls = %d, want 0 while manually unmounted", mounter.mountCalls)
		}
	})
}

func TestCheckStatusForceUnmountsOfflineMountedDevice(t *testing.T) {
	originalScan, originalScanMDNS := discoveryScan, discoveryScanMDNS
	t.Cleanup(func() {
		discoveryScan = originalScan
		discoveryScanMDNS = originalScanMDNS
	})
	discoveryScan = func(time.Duration) ([]discovery.DiscoveredDevice, error) { return nil, nil }
	discoveryScanMDNS = discoveryScan

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate closed port: %v", err)
	}
	closedPort := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	mounter := &fakeMounter{isMounted: true}
	d := newTestDaemon(t, mounter)
	if err := keyring.SaveConfig(keyring.Config{
		PairedDevices: map[string]keyring.DeviceInfo{
			"Offline Phone": {
				Name: "Offline Phone", IP: "127.0.0.1", Port: closedPort, Token: "token",
			},
		},
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}

	for i := 0; i < 3; i++ {
		d.mu.Lock()
		delete(d.nextProbe, "127.0.0.1")
		d.mu.Unlock()
		d.checkStatus(false)
	}
	if mounter.unmountCalls != 1 {
		t.Fatalf("unmount calls = %d, want 1 after three offline probes", mounter.unmountCalls)
	}
}

func TestStartMonitorRunsDiscoveryAndStops(t *testing.T) {
	originalScan, originalScanMDNS := discoveryScan, discoveryScanMDNS
	originalInterval, originalSubnet := monitorInterval, subnetScanInterval
	t.Cleanup(func() {
		discoveryScan = originalScan
		discoveryScanMDNS = originalScanMDNS
		monitorInterval = originalInterval
		subnetScanInterval = originalSubnet
	})
	monitorInterval = 10 * time.Millisecond
	subnetScanInterval = 10 * time.Millisecond
	var calls atomic.Int32
	discoveryScan = func(time.Duration) ([]discovery.DiscoveredDevice, error) {
		calls.Add(1)
		return nil, nil
	}
	discoveryScanMDNS = discoveryScan

	d := newTestDaemon(t, &fakeMounter{})
	d.StartMonitor()
	deadline := time.Now().Add(time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("StartMonitor() did not run discovery")
	}
	d.Stop()
	select {
	case <-d.monitorDone:
	case <-time.After(time.Second):
		t.Fatal("StartMonitor() did not stop after Stop()")
	}
}
