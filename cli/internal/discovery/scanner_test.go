package discovery

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseTXTRecords(t *testing.T) {
	got := parseTXTRecords([]string{"txtvers=1", "name=Phone", "cert_fp=AA:BB", "malformed", "empty="})
	want := map[string]string{"txtvers": "1", "name": "Phone", "cert_fp": "AA:BB", "empty": ""}
	if len(got) != len(want) {
		t.Fatalf("parseTXTRecords() = %#v, want %#v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("parseTXTRecords()[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestScanDeduplicatesAndIgnoresEmptyIPs(t *testing.T) {
	originalMDNS, originalSubnets := scanMDNSFunc, scanSubnetsFunc
	t.Cleanup(func() {
		scanMDNSFunc = originalMDNS
		scanSubnetsFunc = originalSubnets
	})

	scanMDNSFunc = func(ctx context.Context, out chan<- DiscoveredDevice) {
		for _, dev := range []DiscoveredDevice{
			{Name: "Phone 1", IP: "192.0.2.1", Port: 8484},
			{Name: "Phone 1 duplicate", IP: "192.0.2.1", Port: 8484},
			{Name: "Empty IP", IP: "", Port: 8484},
		} {
			select {
			case out <- dev:
			case <-ctx.Done():
				return
			}
		}
	}
	scanSubnetsFunc = func(ctx context.Context, port int, out chan<- DiscoveredDevice) {
		select {
		case out <- DiscoveredDevice{Name: "Phone 2", IP: "192.0.2.2", Port: port}:
		case <-ctx.Done():
		}
	}

	devices, err := Scan(2 * time.Second)
	if err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}
	seen := make(map[string]bool)
	for _, dev := range devices {
		if dev.IP == "" {
			t.Fatal("Scan() returned a device with an empty IP")
		}
		if seen[dev.IP] {
			t.Fatalf("Scan() returned duplicate IP %s", dev.IP)
		}
		seen[dev.IP] = true
	}
	if len(seen) != 2 || !seen["192.0.2.1"] || !seen["192.0.2.2"] {
		t.Fatalf("Scan() devices = %#v", devices)
	}
}

func TestScanTimeoutWithoutDevices(t *testing.T) {
	originalMDNS, originalSubnets := scanMDNSFunc, scanSubnetsFunc
	t.Cleanup(func() {
		scanMDNSFunc = originalMDNS
		scanSubnetsFunc = originalSubnets
	})
	scanMDNSFunc = func(ctx context.Context, out chan<- DiscoveredDevice) {}
	scanSubnetsFunc = func(ctx context.Context, port int, out chan<- DiscoveredDevice) {}

	devices, err := Scan(30 * time.Millisecond)
	if err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}
	if len(devices) != 0 {
		t.Fatalf("Scan() devices = %#v, want empty", devices)
	}
}

func TestScanMDNSDoesNotProbeSubnets(t *testing.T) {
	originalMDNS, originalSubnets := scanMDNSFunc, scanSubnetsFunc
	t.Cleanup(func() {
		scanMDNSFunc = originalMDNS
		scanSubnetsFunc = originalSubnets
	})
	scanMDNSFunc = func(ctx context.Context, out chan<- DiscoveredDevice) {
		select {
		case out <- DiscoveredDevice{Name: "MDNS Phone", IP: "192.0.2.10", Port: 8484}:
		case <-ctx.Done():
		}
	}
	var subnetCalled atomic.Bool
	scanSubnetsFunc = func(ctx context.Context, port int, out chan<- DiscoveredDevice) {
		subnetCalled.Store(true)
	}

	devices, err := ScanMDNS(time.Second)
	if err != nil {
		t.Fatalf("ScanMDNS() failed: %v", err)
	}
	if len(devices) != 1 || devices[0].IP != "192.0.2.10" {
		t.Fatalf("ScanMDNS() devices = %+v", devices)
	}
	if subnetCalled.Load() {
		t.Fatal("ScanMDNS() invoked the subnet probe")
	}
}

func TestGetLocalSubnetPrefixes(t *testing.T) {
	for _, prefix := range getLocalSubnetPrefixes() {
		parts := strings.Split(prefix, ".")
		if len(parts) != 3 {
			t.Fatalf("subnet prefix %q does not have three octets", prefix)
		}
		for _, part := range parts {
			value, err := strconv.Atoi(part)
			if err != nil || value < 0 || value > 255 {
				t.Fatalf("subnet prefix %q has invalid octet %q", prefix, part)
			}
		}
	}
}

func TestIsApsuChallenge(t *testing.T) {
	header := http.Header{}
	header.Set("Www-Authenticate", `Basic realm="Apsu"`)
	if !isApsuChallenge(&http.Response{StatusCode: http.StatusUnauthorized, Header: header}) {
		t.Fatal("expected Apsu challenge to match")
	}
	header.Set("Www-Authenticate", `Basic realm="Other"`)
	if isApsuChallenge(&http.Response{StatusCode: http.StatusUnauthorized, Header: header}) {
		t.Fatal("non-Apsu challenge matched")
	}
	header.Set("Www-Authenticate", `Basic realm="Apsu"`)
	if isApsuChallenge(&http.Response{StatusCode: http.StatusOK, Header: header}) {
		t.Fatal("non-401 response matched as a challenge")
	}
	if !isApsuChallenge(&http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}}) {
		t.Fatal("429 response was not treated as a reachable Apsu server")
	}
}

func TestProbeApsuHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Www-Authenticate", `Basic realm="Apsu"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/api/info":
			_, _ = w.Write([]byte(`{"name":"Probe Phone","folders":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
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

	dev, ok := probeApsuHost(context.Background(), host, port)
	if !ok {
		t.Fatal("probeApsuHost() did not detect the Apsu server")
	}
	if dev.Name != "Probe Phone" || dev.IP != host || dev.Host != host || dev.Port != port {
		t.Fatalf("probeApsuHost() device = %+v", dev)
	}

	nonApsu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Www-Authenticate", `Basic realm="Other"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer nonApsu.Close()
	u, _ = url.Parse(nonApsu.URL)
	host, portString, _ = net.SplitHostPort(u.Host)
	port, _ = strconv.Atoi(portString)
	if _, ok := probeApsuHost(context.Background(), host, port); ok {
		t.Fatal("probeApsuHost() detected a non-Apsu server")
	}

	closedListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate closed port: %v", err)
	}
	closedPort := closedListener.Addr().(*net.TCPAddr).Port
	closedListener.Close()
	if _, ok := probeApsuHost(context.Background(), "127.0.0.1", closedPort); ok {
		t.Fatal("probeApsuHost() detected a closed port")
	}
}
