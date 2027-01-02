package keyring

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeServerKey(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "", want: DefaultKey},
		{name: "Phone A", want: "dev_Phone_A"},
		{name: "My-Phone_2", want: "dev_My-Phone_2"},
		{name: "phone/with:chars!", want: "dev_phone_with_chars_"},
		{name: "Phone (2)", want: "dev_Phone__2_"},
	}
	for _, tt := range tests {
		if got := NormalizeServerKey(tt.name); got != tt.want {
			t.Fatalf("NormalizeServerKey(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestLegacyQSyncConfigIsIgnored(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)
	legacyDir := filepath.Join(tempDir, "qsync")
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatalf("failed to create legacy config dir: %v", err)
	}
	legacyConfig := `{
		"last_server_name": "Legacy Phone",
		"last_server_ip": "192.168.1.50",
		"last_server_port": 8484,
		"paired_devices": {"Legacy Phone": {"name":"Legacy Phone","ip":"192.168.1.50","port":8484}},
		"sync_mappings": {"Legacy Phone": {"Music": "/home/user/Music"}}
	}`
	if err := os.WriteFile(filepath.Join(legacyDir, "client_config.json"), []byte(legacyConfig), 0600); err != nil {
		t.Fatalf("failed to write legacy config: %v", err)
	}

	cfg, err := LoadConfig()
	if err == nil || !os.IsNotExist(err) {
		t.Fatalf("LoadConfig() error = %v, want missing current config", err)
	}
	if cfg.LastServerName != "" || len(cfg.PairedDevices) != 0 || len(cfg.SyncMappings) != 0 {
		t.Fatalf("legacy qSync config was loaded: %+v", cfg)
	}
	if _, err := os.Stat(filepath.Join(tempDir, "apsu", "client_config.json")); !os.IsNotExist(err) {
		t.Fatalf("legacy qSync config was migrated: %v", err)
	}
}

func TestSaveAndLoadConfigNormalizesMaps(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)
	if err := SaveConfig(Config{
		DefaultToken:   "default-token",
		LastServerName: "Phone",
		LastServerIP:   "192.168.1.9",
		LastServerPort: 8484,
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() failed: %v", err)
	}
	if cfg.DefaultToken != "default-token" || cfg.LastServerName != "Phone" {
		t.Fatalf("loaded config = %+v", cfg)
	}
	if cfg.Tokens == nil || cfg.PairedDevices == nil || cfg.SyncMappings == nil {
		t.Fatalf("nil maps were not normalized: %+v", cfg)
	}
}

func TestLoadConfigMalformedJSON(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)
	dir := filepath.Join(tempDir, "apsu")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "client_config.json"), []byte("{"), 0600); err != nil {
		t.Fatalf("failed to write malformed config: %v", err)
	}
	cfg, err := LoadConfig()
	if err == nil {
		t.Fatal("LoadConfig() accepted malformed JSON")
	}
	if cfg.Tokens == nil || cfg.PairedDevices == nil {
		t.Fatalf("maps were not initialized on load error: %+v", cfg)
	}
}

func TestSetSyncMappingsBatchAndPreservation(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)

	if err := SetSyncMappingsBatch("Phone", map[string]string{"A": "/a", "B": "/b"}); err != nil {
		t.Fatalf("SetSyncMappingsBatch() failed: %v", err)
	}
	if err := SetSyncMappingsBatch("Phone", map[string]string{"B": "/new-b", "C": "/c"}); err != nil {
		t.Fatalf("second SetSyncMappingsBatch() failed: %v", err)
	}
	got := GetSyncMappings("Phone")
	want := map[string]string{"A": "/a", "B": "/new-b", "C": "/c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mappings = %#v, want %#v", got, want)
	}

	// EnsureSyncFoldersInConfig must add missing folders without overwriting existing paths.
	if err := SetSyncMapping("Phone", "A", "/custom-a"); err != nil {
		t.Fatalf("SetSyncMapping() failed: %v", err)
	}
	if err := EnsureSyncFoldersInConfig("Phone", []string{"A", "D"}); err != nil {
		t.Fatalf("EnsureSyncFoldersInConfig() failed: %v", err)
	}
	got = GetSyncMappings("Phone")
	if got["A"] != "/custom-a" || got["D"] != "" {
		t.Fatalf("mappings after ensure = %#v", got)
	}

	if err := EnsureSyncFoldersInConfig("", []string{"A"}); err != nil {
		t.Fatalf("EnsureSyncFoldersInConfig() with empty device failed: %v", err)
	}
	if err := EnsureSyncFoldersInConfig("Phone", nil); err != nil {
		t.Fatalf("EnsureSyncFoldersInConfig() with no folders failed: %v", err)
	}
	if len(GetSyncMappings("Unknown")) != 0 {
		t.Fatal("GetSyncMappings() for unknown device should be empty")
	}
}

func TestUpdatePairedDeviceSecureFields(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempDir)

	if err := UpdatePairedDeviceSecure("Secure Phone", "192.168.1.77", 8484, 8485, "CERT-FP", ""); err != nil {
		t.Fatalf("UpdatePairedDeviceSecure() failed: %v", err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() failed: %v", err)
	}
	dev, ok := cfg.PairedDevices["Secure Phone"]
	if !ok {
		t.Fatalf("device not found in %+v", cfg.PairedDevices)
	}
	if dev.IP != "192.168.1.77" || dev.Port != 8484 || dev.TLSPort != 8485 || dev.CertFingerprint != "CERT-FP" {
		t.Fatalf("stored device = %+v", dev)
	}
	if cfg.LastServerName != "Secure Phone" || cfg.LastServerIP != "192.168.1.77" || cfg.LastServerPort != 8484 {
		t.Fatalf("last server fields = %+v", cfg)
	}

	// An empty device name must be a no-op.
	before := len(cfg.PairedDevices)
	if err := UpdatePairedDeviceSecure("", "192.168.1.78", 8484, 0, "", ""); err != nil {
		t.Fatalf("UpdatePairedDeviceSecure(empty name) failed: %v", err)
	}
	after, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() after no-op failed: %v", err)
	}
	if len(after.PairedDevices) != before {
		t.Fatalf("empty device name changed paired devices: %d -> %d", before, len(after.PairedDevices))
	}
}

func TestLookupDevice(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := UpdatePairedDeviceSecure("Secure Phone", "192.168.1.77", 8484, 8485, "CERT-FP", "token"); err != nil {
		t.Fatalf("UpdatePairedDeviceSecure() failed: %v", err)
	}
	for _, tc := range []struct {
		name string
		ip   string
	}{
		{name: "Secure Phone"},
		{name: "secure phone"},
		{ip: "192.168.1.77"},
	} {
		dev, ok := LookupDevice(tc.name, tc.ip)
		if !ok || dev.TLSPort != 8485 || dev.CertFingerprint != "CERT-FP" {
			t.Fatalf("LookupDevice(%q, %q) = %+v, ok=%v", tc.name, tc.ip, dev, ok)
		}
	}
	if _, ok := LookupDevice("missing", "192.0.2.1"); ok {
		t.Fatal("LookupDevice() found an unknown device")
	}
}
