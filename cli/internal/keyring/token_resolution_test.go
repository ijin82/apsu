package keyring

import "testing"

func TestUpdatePairedDeviceSecureStoresDeviceScopedTokens(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Cleanup(func() {
		_ = DeleteToken("Phone A")
		_ = DeleteToken("Phone B")
	})

	if err := UpdatePairedDeviceSecure("Phone A", "192.0.2.10", 8484, 8485, "fp-a", "token-a"); err != nil {
		t.Fatalf("UpdatePairedDeviceSecure(Phone A) failed: %v", err)
	}
	if err := UpdatePairedDeviceSecure("Phone B", "192.0.2.11", 8484, 8485, "fp-b", "token-b"); err != nil {
		t.Fatalf("UpdatePairedDeviceSecure(Phone B) failed: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() failed: %v", err)
	}
	if cfg.DefaultToken != "" {
		t.Fatalf("default token was written: %q", cfg.DefaultToken)
	}
	if _, ok := cfg.Tokens[DefaultKey]; ok {
		t.Fatal("default token key was written to config")
	}

	tokenA, err := GetToken(NormalizeServerKey("Phone A"))
	if err != nil || tokenA != "token-a" {
		t.Fatalf("Phone A token = %q, %v", tokenA, err)
	}
	tokenB, err := GetToken(NormalizeServerKey("Phone B"))
	if err != nil || tokenB != "token-b" {
		t.Fatalf("Phone B token = %q, %v", tokenB, err)
	}
}

func TestResolveDeviceMatrix(t *testing.T) {
	cfg := Config{
		LastServerName: "Phone A",
		LastServerIP:   "192.0.2.99",
		LastServerPort: 9999,
		PairedDevices: map[string]DeviceInfo{
			"Phone A": {Name: "Phone A", IP: "192.0.2.10", Port: 8484},
			"Phone B": {Name: "Phone B", IP: "192.0.2.11", Port: 8485},
		},
	}

	tests := []struct {
		name      string
		requested string
		wantName  string
		wantIP    string
		wantOK    bool
	}{
		{name: "exact", requested: "Phone A", wantName: "Phone A", wantIP: "192.0.2.10", wantOK: true},
		{name: "case-insensitive", requested: "phone b", wantName: "Phone B", wantIP: "192.0.2.11", wantOK: true},
		{name: "missing", requested: "Unknown", wantOK: false},
		{name: "empty uses last server", requested: "", wantName: "Phone A", wantIP: "192.0.2.10", wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev, ok := ResolveDevice(cfg, tt.requested)
			if ok != tt.wantOK {
				t.Fatalf("ResolveDevice(%q) ok = %v, want %v", tt.requested, ok, tt.wantOK)
			}
			if ok && (dev.Name != tt.wantName || dev.IP != tt.wantIP) {
				t.Fatalf("ResolveDevice(%q) = %+v, want name=%q ip=%q", tt.requested, dev, tt.wantName, tt.wantIP)
			}
		})
	}

	lastIPOnly := Config{LastServerName: "Gone", LastServerIP: "192.0.2.99", LastServerPort: 9999}
	dev, ok := ResolveDevice(lastIPOnly, "")
	if !ok || dev.IP != "192.0.2.99" || dev.Port != 9999 {
		t.Fatalf("ResolveDevice() last-server fallback = %+v, %v", dev, ok)
	}
}
