package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"apsu/cli/internal/discovery"
	"apsu/cli/internal/keyring"
	apsusync "apsu/cli/internal/sync"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = old
		_ = r.Close()
	}()

	fn()
	_ = w.Close()
	os.Stdout = old
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("failed to read captured stdout: %v", err)
	}
	return string(data)
}

func TestCommandTreeAndFlags(t *testing.T) {
	names := make(map[string]bool)
	for _, cmd := range rootCmd.Commands() {
		names[cmd.Name()] = true
	}
	for _, want := range []string{"scan", "pair", "mount", "unmount", "status", "sync", "daemon", "service", "version"} {
		if !names[want] {
			t.Fatalf("root command is missing %q", want)
		}
	}

	for _, flag := range []string{"ip", "port", "pin"} {
		if pairCmd.Flags().Lookup(flag) == nil {
			t.Fatalf("pair command is missing --%s", flag)
		}
	}
	if mountCmd.Flags().Lookup("open") == nil {
		t.Fatal("mount command is missing --open")
	}
	for _, flag := range []string{"list", "map", "allow-mass-deletion"} {
		if syncCmd.Flags().Lookup(flag) == nil {
			t.Fatalf("sync command is missing --%s", flag)
		}
	}
	if scanCmd.Flags().Lookup("timeout") == nil {
		t.Fatal("scan command is missing --timeout")
	}

	serviceNames := make(map[string]bool)
	for _, cmd := range serviceCmd.Commands() {
		serviceNames[cmd.Name()] = true
	}
	for _, want := range []string{"install", "uninstall", "start", "stop", "restart", "status"} {
		if !serviceNames[want] {
			t.Fatalf("service command is missing %q", want)
		}
	}

	if sub, _, err := syncCmd.Find([]string{"history"}); err != nil || sub.Name() != "history" {
		t.Fatalf("sync command is missing the history subcommand: %v", err)
	}
}

func TestCorruptClientConfigReportsRepairHint(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := keyring.ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath() failed: %v", err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatalf("failed to write corrupt config: %v", err)
	}

	oldList, oldMap := syncList, syncMap
	t.Cleanup(func() {
		syncList, syncMap = oldList, oldMap
	})
	syncList = false
	syncMap = ""

	commands := []struct {
		name string
		run  func() error
	}{
		{name: "mount", run: func() error { return mountCmd.RunE(mountCmd, nil) }},
		{name: "unmount", run: func() error { return unmountCmd.RunE(unmountCmd, nil) }},
		{name: "status", run: func() error { return statusCmd.RunE(statusCmd, nil) }},
		{name: "sync", run: func() error { return syncCmd.RunE(syncCmd, nil) }},
	}
	for _, command := range commands {
		t.Run(command.name, func(t *testing.T) {
			var runErr error
			output := captureStdout(t, func() {
				runErr = command.run()
			})
			if runErr == nil {
				t.Fatalf("%s command returned nil for a corrupt config", command.name)
			}
			if !strings.Contains(output, "failed to load client config") ||
				!strings.Contains(output, "client_config.json") ||
				!strings.Contains(output, "apsu pair") {
				t.Fatalf("%s output = %q", command.name, output)
			}
		})
	}
}

func TestVersionCommand(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "v9.8.7"

	var runErr error
	output := captureStdout(t, func() {
		runErr = versionCmd.RunE(versionCmd, nil)
	})
	if runErr != nil {
		t.Fatalf("version command failed: %v", runErr)
	}
	if output != "Apsu v9.8.7\n" {
		t.Fatalf("version output = %q", output)
	}
}

func TestGetServicePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := getServicePath()
	if err != nil {
		t.Fatalf("getServicePath() failed: %v", err)
	}
	want := filepath.Join(home, ".config", "systemd", "user", "apsu.service")
	if path != want {
		t.Fatalf("getServicePath() = %q, want %q", path, want)
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		t.Fatalf("systemd user directory was not created: %v", err)
	}
}

func TestSystemdUnitTemplate(t *testing.T) {
	content := fmt.Sprintf(systemdUnitTemplate, "/usr/bin/apsu")
	for _, want := range []string{"[Unit]", "ExecStart=/usr/bin/apsu daemon", "WantedBy=default.target"} {
		if !strings.Contains(content, want) {
			t.Fatalf("unit template is missing %q:\n%s", want, content)
		}
	}
}

func TestPairCommandInvalidPIN(t *testing.T) {
	oldIP, oldPort, oldPIN := pairIP, pairPort, pairPIN
	t.Cleanup(func() {
		pairIP, pairPort, pairPIN = oldIP, oldPort, oldPIN
	})
	pairIP = "192.0.2.1"
	pairPort = 8484
	pairPIN = "123"

	var runErr error
	output := captureStdout(t, func() {
		runErr = pairCmd.RunE(pairCmd, nil)
	})
	if runErr == nil {
		t.Fatal("pair command returned nil for an invalid PIN")
	}
	if !strings.Contains(output, "Invalid PIN") {
		t.Fatalf("pair output = %q", output)
	}
}

func TestSyncCommandValidationWithoutNetwork(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := keyring.SaveConfig(keyring.Config{
		LastServerName: "Phone",
		LastServerIP:   "192.0.2.1",
		LastServerPort: 8484,
		PairedDevices: map[string]keyring.DeviceInfo{
			"Phone": {Name: "Phone", IP: "192.0.2.1", Port: 8484, Token: "token"},
		},
		SyncMappings: map[string]map[string]string{
			"Phone": {"Music": "/tmp/music"},
		},
	}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}

	oldList, oldMap := syncList, syncMap
	t.Cleanup(func() {
		syncList, syncMap = oldList, oldMap
	})

	syncList = false
	syncMap = "invalid-map"
	var runErr error
	output := captureStdout(t, func() {
		runErr = syncCmd.RunE(syncCmd, nil)
	})
	if runErr == nil {
		t.Fatal("sync command returned nil for an invalid --map value")
	}
	if !strings.Contains(output, "Invalid --map format") {
		t.Fatalf("sync --map output = %q", output)
	}

	syncList = true
	syncMap = ""
	output = captureStdout(t, func() {
		runErr = syncCmd.RunE(syncCmd, nil)
	})
	if runErr != nil {
		t.Fatalf("sync --list failed: %v", runErr)
	}
	if !strings.Contains(output, "Sync Folder Mappings") || !strings.Contains(output, "Music") {
		t.Fatalf("sync --list output = %q", output)
	}
}

func TestSyncCommandNoPairedDevice(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := keyring.SaveConfig(keyring.Config{}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	oldList, oldMap := syncList, syncMap
	t.Cleanup(func() {
		syncList, syncMap = oldList, oldMap
	})
	syncList = false
	syncMap = ""

	var runErr error
	output := captureStdout(t, func() {
		runErr = syncCmd.RunE(syncCmd, nil)
	})
	if runErr == nil {
		t.Fatal("sync command returned nil without a paired device")
	}
	if !strings.Contains(output, "No device specified") {
		t.Fatalf("sync output = %q", output)
	}
}

func TestMountCommandNoDeviceReturnsError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := keyring.SaveConfig(keyring.Config{}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}
	oldScan := scanDevices
	t.Cleanup(func() { scanDevices = oldScan })
	scanDevices = func(time.Duration) ([]discovery.DiscoveredDevice, error) {
		return nil, nil
	}

	var runErr error
	output := captureStdout(t, func() {
		runErr = mountCmd.RunE(mountCmd, nil)
	})
	if runErr == nil {
		t.Fatal("mount command returned nil without a device")
	}
	if !strings.Contains(output, "Phone not found") {
		t.Fatalf("mount output = %q", output)
	}
}

func TestServiceCommandPropagatesFailure(t *testing.T) {
	fakeBin := t.TempDir()
	script := "#!/bin/sh\necho simulated-systemctl-failure >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "systemctl"), []byte(script), 0755); err != nil {
		t.Fatalf("failed to write fake systemctl: %v", err)
	}
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	var runErr error
	_ = captureStdout(t, func() {
		runErr = serviceStartCmd.RunE(serviceStartCmd, nil)
	})
	if runErr == nil {
		t.Fatal("service start returned nil when systemctl failed")
	}
}

func TestUnmountAndStatusCommandsWithoutDevices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := keyring.SaveConfig(keyring.Config{}); err != nil {
		t.Fatalf("SaveConfig() failed: %v", err)
	}

	var unmountErr error
	unmountOutput := captureStdout(t, func() {
		unmountErr = unmountCmd.RunE(unmountCmd, nil)
	})
	if unmountErr == nil {
		t.Fatal("unmount command returned nil without a known phone")
	}
	if !strings.Contains(unmountOutput, "No known phone recorded") {
		t.Fatalf("unmount output = %q", unmountOutput)
	}

	var statusErr error
	statusOutput := captureStdout(t, func() {
		statusErr = statusCmd.RunE(statusCmd, nil)
	})
	if statusErr != nil {
		t.Fatalf("status command failed: %v", statusErr)
	}
	if !strings.Contains(statusOutput, "No paired devices") {
		t.Fatalf("status output = %q", statusOutput)
	}
}

func TestSyncHistoryCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	logger, err := apsusync.NewSyncLogger("")
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "a.txt", "1 byte")
	if err := logger.EndSession("SUCCESS", "done"); err != nil {
		t.Fatalf("EndSession() failed: %v", err)
	}

	oldLimit := syncHistoryLimit
	t.Cleanup(func() { syncHistoryLimit = oldLimit })
	syncHistoryLimit = 5
	var runErr error
	output := captureStdout(t, func() {
		runErr = syncHistoryCmd.RunE(syncHistoryCmd, nil)
	})
	if runErr != nil {
		t.Fatalf("sync history command failed: %v", runErr)
	}
	for _, want := range []string{"CREATE FILE", "Status: SUCCESS", "done"} {
		if !strings.Contains(output, want) {
			t.Fatalf("sync history output missing %q: %q", want, output)
		}
	}
}

func TestSyncHistoryClearCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	logger, err := apsusync.NewSyncLogger("")
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "a.txt", "1 byte")
	if err := logger.EndSession("SUCCESS", "done"); err != nil {
		t.Fatalf("EndSession() failed: %v", err)
	}

	oldClear := syncHistoryClear
	t.Cleanup(func() { syncHistoryClear = oldClear })
	syncHistoryClear = true
	var runErr error
	output := captureStdout(t, func() {
		runErr = syncHistoryCmd.RunE(syncHistoryCmd, nil)
	})
	if runErr != nil {
		t.Fatalf("sync history --clear command failed: %v", runErr)
	}
	if !strings.Contains(output, "Sync history cleared") {
		t.Fatalf("clear output = %q", output)
	}
	logPath, err := apsusync.GetLogPath()
	if err != nil {
		t.Fatalf("GetLogPath() failed: %v", err)
	}
	sessions, err := apsusync.ReadHistory(logPath, 5)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("history after clear = %#v, err=%v", sessions, err)
	}
}
