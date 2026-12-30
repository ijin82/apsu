package discovery

import (
	"errors"
	"net"
	"reflect"
	"strings"
	"testing"
)

type fakeMDNSServer struct {
	shutdowns int
}

func (f *fakeMDNSServer) Shutdown() {
	f.shutdowns++
}

type mdnsCall struct {
	instance string
	service  string
	domain   string
	port     int
	txt      []string
	ifaces   []net.Interface
}

func withFakeRegister(t *testing.T, fn func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error)) {
	t.Helper()
	original := registerMDNS
	registerMDNS = fn
	t.Cleanup(func() {
		registerMDNS = original
	})
}

func TestBuildTXTRecords(t *testing.T) {
	tests := []struct {
		name        string
		serviceName string
		port        int
		tlsPort     int
		certFP      string
		want        []string
	}{
		{
			name:        "plain",
			serviceName: "Phone",
			port:        8484,
			want:        []string{"txtvers=1", "name=Phone", "port=8484"},
		},
		{
			name:        "secure",
			serviceName: "Phone",
			port:        8484,
			tlsPort:     8485,
			certFP:      "ABC123",
			want:        []string{"txtvers=1", "name=Phone", "port=8484", "tls_port=8485", "cert_fp=ABC123"},
		},
		{
			name:        "tls without fingerprint",
			serviceName: "Phone",
			port:        9000,
			tlsPort:     9001,
			want:        []string{"txtvers=1", "name=Phone", "port=9000", "tls_port=9001"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildTXTRecords(tt.serviceName, tt.port, tt.tlsPort, tt.certFP)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("buildTXTRecords() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestStartRegistersService(t *testing.T) {
	fake := &fakeMDNSServer{}
	var got mdnsCall
	withFakeRegister(t, func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
		got = mdnsCall{instance: instance, service: service, domain: domain, port: port, txt: txt, ifaces: ifaces}
		return fake, nil
	})

	b := NewBroadcaster()
	if err := b.Start("Phone", 8484); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	if got.instance != "Phone" || got.service != "_apsu._tcp" || got.domain != "local." || got.port != 8484 {
		t.Fatalf("unexpected registration: %#v", got)
	}
	if want := []string{"txtvers=1", "name=Phone", "port=8484"}; !reflect.DeepEqual(got.txt, want) {
		t.Fatalf("TXT records = %#v, want %#v", got.txt, want)
	}
	if got.ifaces != nil {
		t.Fatalf("ifaces = %#v, want nil", got.ifaces)
	}
	if b.server != fake {
		t.Fatalf("broadcaster server = %#v, want fake", b.server)
	}
}

func TestStartSecureRegistersService(t *testing.T) {
	fake := &fakeMDNSServer{}
	var got mdnsCall
	withFakeRegister(t, func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
		got = mdnsCall{instance: instance, service: service, domain: domain, port: port, txt: txt, ifaces: ifaces}
		return fake, nil
	})

	b := NewBroadcaster()
	if err := b.StartSecure("Phone", 8484, 8485, "ABC123"); err != nil {
		t.Fatalf("StartSecure() failed: %v", err)
	}

	want := []string{"txtvers=1", "name=Phone", "port=8484", "tls_port=8485", "cert_fp=ABC123"}
	if !reflect.DeepEqual(got.txt, want) {
		t.Fatalf("TXT records = %#v, want %#v", got.txt, want)
	}
	if b.server != fake {
		t.Fatalf("broadcaster server = %#v, want fake", b.server)
	}
}

func TestStartSecureReplacesExistingRegistration(t *testing.T) {
	first := &fakeMDNSServer{}
	second := &fakeMDNSServer{}
	calls := 0
	withFakeRegister(t, func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
		calls++
		if calls == 1 {
			return first, nil
		}
		return second, nil
	})

	b := NewBroadcaster()
	if err := b.StartSecure("Phone", 8484, 8485, "FP1"); err != nil {
		t.Fatalf("first StartSecure() failed: %v", err)
	}
	if err := b.StartSecure("Phone", 8484, 8485, "FP2"); err != nil {
		t.Fatalf("second StartSecure() failed: %v", err)
	}

	if first.shutdowns != 1 {
		t.Fatalf("first server shutdowns = %d, want 1", first.shutdowns)
	}
	if b.server != second {
		t.Fatalf("broadcaster server = %#v, want second fake", b.server)
	}
}

func TestStartSecureRegisterError(t *testing.T) {
	withFakeRegister(t, func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
		return nil, errors.New("boom")
	})

	b := NewBroadcaster()
	err := b.StartSecure("Phone", 8484, 8485, "FP")
	if err == nil {
		t.Fatal("StartSecure() succeeded despite registration error")
	}
	if !strings.Contains(err.Error(), "failed to register mDNS service") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.server != nil {
		t.Fatalf("broadcaster server = %#v, want nil", b.server)
	}
	b.Stop()
}

func TestStopIsIdempotent(t *testing.T) {
	fake := &fakeMDNSServer{}
	withFakeRegister(t, func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
		return fake, nil
	})

	b := NewBroadcaster()
	b.Stop()
	if err := b.Start("Phone", 8484); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	b.Stop()
	b.Stop()

	if fake.shutdowns != 1 {
		t.Fatalf("shutdowns = %d, want 1", fake.shutdowns)
	}
	if b.server != nil {
		t.Fatalf("broadcaster server = %#v, want nil", b.server)
	}
}
