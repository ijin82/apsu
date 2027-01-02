package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	configDir := filepath.Join(t.TempDir(), "config")
	mgr, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed: %v", err)
	}
	return mgr
}

func TestRevokeDevicePreservesConfigurationEditedAfterLoad(t *testing.T) {
	mgr := newTestManager(t)
	if err := mgr.AddTrustedDevice("revoke", "Old PC"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.AddTrustedDevice("keep", "Other PC"); err != nil {
		t.Fatal(err)
	}
	other, err := NewManager(mgr.ConfigDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := other.SetServerSettings("New phone name", 9191); err != nil {
		t.Fatal(err)
	}
	if _, err := other.AddFolder("New share", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(mgr.configPath, mgr.lastLoaded, mgr.lastLoaded); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RevokeDevice("revoke"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewManager(mgr.ConfigDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := reloaded.GetConfig()
	if cfg.ServerName != "New phone name" || cfg.Port != 9191 || len(cfg.Folders) != 1 || cfg.Folders[0].Name != "New share" {
		t.Fatalf("unrelated settings were not preserved: name=%q port=%d folders=%+v", cfg.ServerName, cfg.Port, cfg.Folders)
	}
	if len(cfg.TrustedDevices) != 1 || cfg.TrustedDevices[HashToken("keep")].DeviceName != "Other PC" {
		t.Fatal("expected only the other trusted device to remain")
	}
}

func TestNewManagerCreatesDefaultConfig(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	mgr, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed: %v", err)
	}

	if got := mgr.ConfigDir(); got != configDir {
		t.Fatalf("ConfigDir() = %q, want %q", got, configDir)
	}

	if _, err := os.Stat(filepath.Join(configDir, "apsu_config.json")); err != nil {
		t.Fatalf("default config file was not created: %v", err)
	}

	cfg := mgr.GetConfig()
	if cfg.ServerName != "Apsu Android" {
		t.Fatalf("ServerName = %q, want %q", cfg.ServerName, "Apsu Android")
	}
	if cfg.Port != 8484 {
		t.Fatalf("Port = %d, want 8484", cfg.Port)
	}
	if cfg.Folders == nil || len(cfg.Folders) != 0 {
		t.Fatalf("Folders = %#v, want empty non-nil slice", cfg.Folders)
	}
	if cfg.TrustedDevices == nil || len(cfg.TrustedDevices) != 0 {
		t.Fatalf("TrustedDevices = %#v, want empty non-nil map", cfg.TrustedDevices)
	}
}

func TestNewManagerRejectsInvalidConfigDir(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(filePath, []byte("x"), 0600); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}
	if _, err := NewManager(filePath); err == nil {
		t.Fatal("NewManager() succeeded for a regular file as config dir")
	}
}

func TestNewManagerRejectsCorruptConfig(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "apsu_config.json"), []byte("{not-json"), 0600); err != nil {
		t.Fatalf("failed to write corrupt config: %v", err)
	}
	if _, err := NewManager(configDir); err == nil {
		t.Fatal("NewManager() succeeded on corrupt JSON")
	}
}

func TestNewManagerRecoversFromConfigBackup(t *testing.T) {
	mgr := newTestManager(t)
	configDir := mgr.ConfigDir()
	if err := mgr.SetServerSettings("Good Phone", 9000); err != nil {
		t.Fatalf("SetServerSettings(good) failed: %v", err)
	}
	if err := mgr.SetServerSettings("Latest Phone", 9001); err != nil {
		t.Fatalf("SetServerSettings(latest) failed: %v", err)
	}
	primary := filepath.Join(configDir, "apsu_config.json")
	if _, err := os.Stat(primary + ".bak"); err != nil {
		t.Fatalf("backup was not created: %v", err)
	}
	if err := os.WriteFile(primary, []byte("{corrupt"), 0600); err != nil {
		t.Fatalf("failed to corrupt primary config: %v", err)
	}

	recovered, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed to recover from backup: %v", err)
	}
	cfg := recovered.GetConfig()
	if cfg.ServerName != "Good Phone" || cfg.Port != 9000 {
		t.Fatalf("recovered config = %+v, want previous backup state", cfg)
	}
	if data, err := os.ReadFile(primary); err != nil || strings.Contains(string(data), "corrupt") {
		t.Fatalf("primary config was not restored: err=%v data=%q", err, string(data))
	}
}

func TestUpdateDeviceLastUsedIsBatchedAndFlushed(t *testing.T) {
	mgr := newTestManager(t)
	if err := mgr.AddTrustedDevice("burst-token", "Desktop"); err != nil {
		t.Fatalf("AddTrustedDevice() failed: %v", err)
	}
	hash := HashToken("burst-token")
	saveCount := mgr.saveCount
	for i := 0; i < 200; i++ {
		mgr.UpdateDeviceLastUsed("burst-token")
	}
	if mgr.saveCount > saveCount+1 {
		t.Fatalf("UpdateDeviceLastUsed() wrote %d times for a 200-request burst", mgr.saveCount-saveCount)
	}
	if !mgr.lastUsedDirty {
		t.Fatal("last-used update was not marked dirty")
	}
	lastUsed := mgr.GetConfig().TrustedDevices[hash].LastUsed
	if err := mgr.Flush(); err != nil {
		t.Fatalf("Flush() failed: %v", err)
	}
	if mgr.lastUsedDirty {
		t.Fatal("Flush() did not clear the dirty flag")
	}
	reloaded, err := NewManager(mgr.ConfigDir())
	if err != nil {
		t.Fatalf("NewManager() reload failed: %v", err)
	}
	if got := reloaded.GetConfig().TrustedDevices[hash].LastUsed; !got.Equal(lastUsed) {
		t.Fatalf("persisted LastUsed = %v, want %v", got, lastUsed)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	mgr := newTestManager(t)
	folderPath := filepath.Join(t.TempDir(), "Docs")
	folder, err := mgr.AddFolderSync("Docs", folderPath, true)
	if err != nil {
		t.Fatalf("AddFolderSync() failed: %v", err)
	}
	if !strings.HasPrefix(folder.ID, "f_") {
		t.Fatalf("folder ID = %q, want f_ prefix", folder.ID)
	}
	if !folder.IsSync {
		t.Fatal("AddFolderSync() did not set IsSync")
	}
	if err := mgr.AddTrustedDevice("round-trip-token", "Desktop"); err != nil {
		t.Fatalf("AddTrustedDevice() failed: %v", err)
	}
	if err := mgr.SetServerSettings("My Phone", 9000); err != nil {
		t.Fatalf("SetServerSettings() failed: %v", err)
	}

	reloaded, err := NewManager(mgr.ConfigDir())
	if err != nil {
		t.Fatalf("NewManager() reload failed: %v", err)
	}
	cfg := reloaded.GetConfig()
	if cfg.ServerName != "My Phone" {
		t.Fatalf("ServerName = %q, want %q", cfg.ServerName, "My Phone")
	}
	if cfg.Port != 9000 {
		t.Fatalf("Port = %d, want 9000", cfg.Port)
	}
	if len(cfg.Folders) != 1 {
		t.Fatalf("len(Folders) = %d, want 1", len(cfg.Folders))
	}
	if cfg.Folders[0].Name != "Docs" || cfg.Folders[0].Path != folderPath || !cfg.Folders[0].IsSync {
		t.Fatalf("reloaded folder = %#v", cfg.Folders[0])
	}

	hash := HashToken("round-trip-token")
	dev, ok := cfg.TrustedDevices[hash]
	if !ok {
		t.Fatalf("trusted device with hash %s was not persisted", hash)
	}
	if dev.DeviceName != "Desktop" || dev.TokenHash != hash {
		t.Fatalf("reloaded device = %#v", dev)
	}
}

func TestAddFolderRejectsCaseInsensitiveDuplicateName(t *testing.T) {
	mgr := newTestManager(t)
	if _, err := mgr.AddFolder("Docs", filepath.Join(t.TempDir(), "Docs")); err != nil {
		t.Fatalf("AddFolder(Docs) failed: %v", err)
	}
	if _, err := mgr.AddFolder("docs", filepath.Join(t.TempDir(), "docs")); err == nil {
		t.Fatal("AddFolder(docs) accepted a case-insensitive duplicate name")
	}
}

func TestGetConfigReturnsDefensiveCopies(t *testing.T) {
	mgr := newTestManager(t)
	if _, err := mgr.AddFolder("Docs", filepath.Join(t.TempDir(), "Docs")); err != nil {
		t.Fatalf("AddFolder() failed: %v", err)
	}
	if err := mgr.AddTrustedDevice("copy-token", "Desktop"); err != nil {
		t.Fatalf("AddTrustedDevice() failed: %v", err)
	}

	cfg := mgr.GetConfig()
	cfg.Folders[0].Name = "Mutated"
	cfg.TrustedDevices["injected"] = TrustedDevice{DeviceName: "Injected"}

	fresh := mgr.GetConfig()
	if fresh.Folders[0].Name != "Docs" {
		t.Fatalf("mutating returned Folders changed manager state: %q", fresh.Folders[0].Name)
	}
	if _, ok := fresh.TrustedDevices["injected"]; ok {
		t.Fatal("mutating returned TrustedDevices changed manager state")
	}
}

func TestAddFolderValidationAndDuplicates(t *testing.T) {
	mgr := newTestManager(t)

	if _, err := mgr.AddFolder("Empty", "   "); err == nil {
		t.Fatal("AddFolder() accepted an empty path")
	}

	first, err := mgr.AddFolder("Docs", "/tmp/apsu-docs")
	if err != nil {
		t.Fatalf("AddFolder() failed: %v", err)
	}
	if _, err := mgr.AddFolder("Other", "/tmp/apsu-docs"); err == nil {
		t.Fatal("AddFolder() accepted a duplicate path")
	}
	if _, err := mgr.AddFolder("Docs", "/tmp/apsu-other"); err == nil {
		t.Fatal("AddFolder() accepted a duplicate name")
	}

	second, err := mgr.AddFolderSync("Music", "/tmp/apsu-music", true)
	if err != nil {
		t.Fatalf("AddFolderSync() failed: %v", err)
	}
	if first.ID == second.ID {
		t.Fatalf("duplicate folder IDs: %q", first.ID)
	}
	if !second.IsSync {
		t.Fatal("AddFolderSync() did not set IsSync")
	}
}

func TestRemoveFolder(t *testing.T) {
	mgr := newTestManager(t)
	folder, err := mgr.AddFolder("Docs", "/tmp/apsu-docs")
	if err != nil {
		t.Fatalf("AddFolder() failed: %v", err)
	}
	if err := mgr.RemoveFolder(folder.ID); err != nil {
		t.Fatalf("RemoveFolder() failed: %v", err)
	}
	if err := mgr.RemoveFolder("missing-id"); err == nil {
		t.Fatal("RemoveFolder() succeeded for a missing folder")
	}

	reloaded, err := NewManager(mgr.ConfigDir())
	if err != nil {
		t.Fatalf("NewManager() reload failed: %v", err)
	}
	if got := reloaded.GetConfig().Folders; len(got) != 0 {
		t.Fatalf("Folders after removal = %#v, want empty", got)
	}
}

func TestTrustedDeviceLifecycle(t *testing.T) {
	mgr := newTestManager(t)
	if err := mgr.AddTrustedDevice("secret-token", "Desktop"); err != nil {
		t.Fatalf("AddTrustedDevice() failed: %v", err)
	}
	hash := HashToken("secret-token")
	dev, ok := mgr.GetConfig().TrustedDevices[hash]
	if !ok {
		t.Fatalf("trusted device hash %s not found", hash)
	}
	if dev.TokenHash != hash || dev.DeviceName != "Desktop" {
		t.Fatalf("stored device = %#v", dev)
	}
	if dev.CreatedAt.IsZero() || dev.LastUsed.IsZero() {
		t.Fatalf("timestamps were not set: %#v", dev)
	}

	time.Sleep(2 * time.Millisecond)
	mgr.UpdateDeviceLastUsed("secret-token")
	afterRaw := mgr.GetConfig().TrustedDevices[hash]
	if !afterRaw.LastUsed.After(dev.LastUsed) {
		t.Fatalf("UpdateDeviceLastUsed(raw token) did not update LastUsed")
	}

	time.Sleep(2 * time.Millisecond)
	mgr.UpdateDeviceLastUsed(hash)
	afterHash := mgr.GetConfig().TrustedDevices[hash]
	if !afterHash.LastUsed.After(afterRaw.LastUsed) {
		t.Fatalf("UpdateDeviceLastUsed(hash) did not update LastUsed")
	}

	if err := mgr.RevokeDevice("secret-token"); err != nil {
		t.Fatalf("RevokeDevice(raw token) failed: %v", err)
	}
	if _, ok := mgr.GetConfig().TrustedDevices[hash]; ok {
		t.Fatal("RevokeDevice(raw token) left the device in place")
	}

	if err := mgr.AddTrustedDevice("secret-token-2", "Desktop 2"); err != nil {
		t.Fatalf("AddTrustedDevice() failed: %v", err)
	}
	hash2 := HashToken("secret-token-2")
	if err := mgr.RevokeDevice(hash2); err != nil {
		t.Fatalf("RevokeDevice(hash) failed: %v", err)
	}
	if _, ok := mgr.GetConfig().TrustedDevices[hash2]; ok {
		t.Fatal("RevokeDevice(hash) left the device in place")
	}
}

func TestLoadDoesNotMigratePlaintextTokens(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	legacyConfig := `{
		"server_name": "Legacy",
		"port": 8484,
		"folders": [],
		"trusted_devices": {
			"raw-key-token": {
				"device_name": "Raw Key PC",
				"created_at": "2025-01-02T03:04:05Z",
				"last_used": "2025-01-02T03:04:05Z"
			},
			"key-with-token": {
				"token": "plain-token-value",
				"device_name": "Token Field PC",
				"created_at": "2025-02-03T04:05:06Z",
				"last_used": "2025-02-03T04:05:06Z"
			}
		}
	}`
	configPath := filepath.Join(configDir, "apsu_config.json")
	if err := os.WriteFile(configPath, []byte(legacyConfig), 0600); err != nil {
		t.Fatalf("failed to write legacy config: %v", err)
	}

	mgr, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed: %v", err)
	}
	cfg := mgr.GetConfig()
	rawHash := HashToken("raw-key-token")
	plainHash := HashToken("plain-token-value")

	if _, ok := cfg.TrustedDevices[rawHash]; ok {
		t.Fatal("raw key token was hashed during load")
	}
	if _, ok := cfg.TrustedDevices[plainHash]; ok {
		t.Fatal("plaintext token field was hashed during load")
	}

	onDisk, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed to read legacy config: %v", err)
	}
	text := string(onDisk)
	if strings.Contains(text, rawHash) || strings.Contains(text, plainHash) {
		t.Fatal("legacy config was migrated to hashed token keys")
	}
}

func TestLoadNormalizesLegacyConfig(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	config := `{
		"server_name": "",
		"port": 0,
		"folders": [{"id":"f_1","name":"DCIM","path":"content://com.android.externalstorage.documents/tree/primary%3ADCIM"}],
		"trusted_devices": null
	}`
	if err := os.WriteFile(filepath.Join(configDir, "apsu_config.json"), []byte(config), 0600); err != nil {
		t.Fatalf("failed to write legacy config: %v", err)
	}

	mgr, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed: %v", err)
	}
	cfg := mgr.GetConfig()
	if cfg.ServerName != "Apsu Android" {
		t.Fatalf("ServerName = %q, want default", cfg.ServerName)
	}
	if cfg.Port != 8484 {
		t.Fatalf("Port = %d, want default 8484", cfg.Port)
	}
	if cfg.TrustedDevices == nil {
		t.Fatal("TrustedDevices is nil after loading null")
	}
	if len(cfg.Folders) != 1 || cfg.Folders[0].Path != "/storage/emulated/0/DCIM" {
		t.Fatalf("folder path was not normalized: %#v", cfg.Folders)
	}
}

func TestGetConfigReloadsExternalChanges(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "config")
	mgr, err := NewManager(configDir)
	if err != nil {
		t.Fatalf("NewManager() failed: %v", err)
	}

	configPath := filepath.Join(configDir, "apsu_config.json")
	updated := `{"server_name":"External","port":9001,"folders":[],"trusted_devices":{}}`
	if err := os.WriteFile(configPath, []byte(updated), 0600); err != nil {
		t.Fatalf("failed to write external config: %v", err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(configPath, future, future); err != nil {
		t.Fatalf("failed to set config mtime: %v", err)
	}

	cfg := mgr.GetConfig()
	if cfg.ServerName != "External" || cfg.Port != 9001 {
		t.Fatalf("GetConfig() did not reload external changes: %#v", cfg)
	}
}

func TestSetServerSettings(t *testing.T) {
	mgr := newTestManager(t)
	if err := mgr.SetServerSettings("New Name", 12345); err != nil {
		t.Fatalf("SetServerSettings() failed: %v", err)
	}
	cfg := mgr.GetConfig()
	if cfg.ServerName != "New Name" || cfg.Port != 12345 {
		t.Fatalf("settings were not updated: %#v", cfg)
	}
	if err := mgr.SetServerSettings("", 0); err != nil {
		t.Fatalf("SetServerSettings() with empty values failed: %v", err)
	}
	cfg = mgr.GetConfig()
	if cfg.ServerName != "New Name" || cfg.Port != 12345 {
		t.Fatalf("empty settings cleared existing values: %#v", cfg)
	}
}

func TestHashToken(t *testing.T) {
	got := HashToken("apsu-token")
	want := "c286e4a2ecd150721a0bbdebd2bed8ce85e4ace5c3b8043b2aa474670ad46b80"
	if got != want {
		t.Fatalf("HashToken() = %q, want %q", got, want)
	}
	if HashToken("") == HashToken("apsu-token") {
		t.Fatal("HashToken() returned the same hash for different inputs")
	}
}
