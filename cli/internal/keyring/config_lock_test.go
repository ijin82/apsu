package keyring

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func runConfigLockHelper(t *testing.T, mode string, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestConfigLockHelperProcess$")
	cmd.Env = append(os.Environ(), append([]string{"APSU_CONFIG_LOCK_HELPER=" + mode}, env...)...)
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start helper process: %v", err)
	}
	return cmd
}

func TestConfigLockHelperProcess(t *testing.T) {
	mode := os.Getenv("APSU_CONFIG_LOCK_HELPER")
	if mode == "" {
		return
	}
	readyPath := os.Getenv("APSU_CONFIG_LOCK_READY")
	releasePath := os.Getenv("APSU_CONFIG_LOCK_RELEASE")

	switch mode {
	case "hold":
		path, err := getConfigPath()
		if err != nil {
			t.Fatalf("getConfigPath() failed: %v", err)
		}
		unlock, err := acquireConfigLock(path)
		if err != nil {
			t.Fatalf("acquireConfigLock() failed: %v", err)
		}
		if err := os.WriteFile(readyPath, []byte("ready"), 0600); err != nil {
			t.Fatalf("failed to signal ready: %v", err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if _, err := os.Stat(releasePath); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for the release signal")
			}
			time.Sleep(10 * time.Millisecond)
		}
		unlock()
	case "set":
		device := os.Getenv("APSU_CONFIG_LOCK_DEVICE")
		localPath := os.Getenv("APSU_CONFIG_LOCK_LOCAL")
		if err := SetSyncMapping(device, "Music", localPath); err != nil {
			t.Fatalf("SetSyncMapping(%s) failed: %v", device, err)
		}
	}
	os.Exit(0)
}

func TestConfigLockSerializesAcrossProcesses(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveConfig(Config{}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	readyPath := filepath.Join(t.TempDir(), "ready")
	releasePath := filepath.Join(t.TempDir(), "release")
	cmd := runConfigLockHelper(t, "hold",
		"APSU_CONFIG_LOCK_READY="+readyPath,
		"APSU_CONFIG_LOCK_RELEASE="+releasePath,
	)

	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(readyPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("helper process did not acquire the config lock in time")
		}
		time.Sleep(10 * time.Millisecond)
	}

	saveDone := make(chan error, 1)
	go func() {
		saveDone <- SaveConfig(Config{LastServerName: "Phone"})
	}()
	select {
	case err := <-saveDone:
		_ = cmd.Process.Kill()
		t.Fatalf("SaveConfig() did not wait for the cross-process lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := os.WriteFile(releasePath, []byte("release"), 0600); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("failed to signal the helper process: %v", err)
	}
	if err := <-saveDone; err != nil {
		t.Fatalf("SaveConfig() failed after the lock was released: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper process failed: %v", err)
	}
}

func TestConcurrentConfigWritesAcrossProcesses(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveConfig(Config{}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}

	devices := []string{"PhoneA", "PhoneB", "PhoneC", "PhoneD"}
	cmds := make([]*exec.Cmd, 0, len(devices))
	for _, device := range devices {
		cmd := runConfigLockHelper(t, "set",
			"APSU_CONFIG_LOCK_DEVICE="+device,
			"APSU_CONFIG_LOCK_LOCAL=/tmp/"+device,
		)
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper process failed: %v", err)
		}
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() failed: %v", err)
	}
	for _, device := range devices {
		if got := cfg.SyncMappings[device]["Music"]; got != "/tmp/"+device {
			t.Fatalf("mapping for %s = %q, want %q", device, got, "/tmp/"+device)
		}
	}
}
