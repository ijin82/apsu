package discovery

import (
	"fmt"
	"net"
	"strconv"
	"sync"

	"github.com/grandcat/zeroconf"
)

type mdnsServer interface {
	Shutdown()
}

var registerMDNS = func(instance, service, domain string, port int, txt []string, ifaces []net.Interface) (mdnsServer, error) {
	return zeroconf.Register(instance, service, domain, port, txt, ifaces)
}

type Broadcaster struct {
	mu     sync.Mutex
	server mdnsServer
}

func NewBroadcaster() *Broadcaster {
	return &Broadcaster{}
}

func (b *Broadcaster) Start(serviceName string, port int) error {
	return b.StartSecure(serviceName, port, 0, "")
}

func (b *Broadcaster) StartSecure(serviceName string, port int, tlsPort int, certFP string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.server != nil {
		b.server.Shutdown()
		b.server = nil
	}

	server, err := registerMDNS(serviceName, "_apsu._tcp", "local.", port, buildTXTRecords(serviceName, port, tlsPort, certFP), nil)
	if err != nil {
		return fmt.Errorf("failed to register mDNS service: %w", err)
	}

	b.server = server
	return nil
}

func buildTXTRecords(serviceName string, port int, tlsPort int, certFP string) []string {
	txtRecords := []string{
		"txtvers=1",
		"name=" + serviceName,
		"port=" + strconv.Itoa(port),
	}
	if tlsPort > 0 {
		txtRecords = append(txtRecords, "tls_port="+strconv.Itoa(tlsPort))
	}
	if certFP != "" {
		txtRecords = append(txtRecords, "cert_fp="+certFP)
	}
	return txtRecords
}

func (b *Broadcaster) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.server != nil {
		b.server.Shutdown()
		b.server = nil
	}
}
