package keyring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPathHonorsXDGConfigHome(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	path, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath() failed: %v", err)
	}
	if want := filepath.Join(configHome, "apsu", "client_config.json"); path != want {
		t.Fatalf("ConfigPath() = %q, want %q", path, want)
	}
}

func TestSaveConfigCleansTemporaryFiles(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := SaveConfig(Config{LastServerName: "Phone"}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(configHome, "apsu"))
	if err != nil {
		t.Fatalf("failed to read config dir: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("temporary config file left behind: %s", entry.Name())
		}
	}
}

func TestConfigErrorsWhenConfigHomeIsFile(t *testing.T) {
	configHome := filepath.Join(t.TempDir(), "config-file")
	if err := os.WriteFile(configHome, []byte("not a directory"), 0600); err != nil {
		t.Fatalf("failed to write config home file: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	if _, err := ConfigPath(); err == nil {
		t.Fatal("ConfigPath() succeeded with a file as XDG_CONFIG_HOME")
	}
	if err := SaveConfig(Config{}); err == nil {
		t.Fatal("SaveConfig() succeeded with a file as XDG_CONFIG_HOME")
	}
	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() succeeded with a file as XDG_CONFIG_HOME")
	}
}

func TestConfigLockReportsUnusableLockPath(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	path, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath() failed: %v", err)
	}
	if err := os.Mkdir(path+".lock", 0700); err != nil {
		t.Fatalf("failed to create lock directory: %v", err)
	}
	if err := SaveConfig(Config{}); err == nil {
		t.Fatal("SaveConfig() succeeded even though the lock path is a directory")
	}
}
