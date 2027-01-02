package dbus

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDevicesContractFixtureMatchesDaemonShape(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "contracts", "devices.json"))
	if err != nil {
		t.Fatalf("failed to read devices fixture: %v", err)
	}
	var devices []DeviceStatus
	if err := json.Unmarshal(data, &devices); err != nil {
		t.Fatalf("devices fixture does not match []DeviceStatus: %v", err)
	}
	if len(devices) != 1 || devices[0].Name != "Test Phone" || !devices[0].IsPaired ||
		devices[0].ConnectionState != "connected" || len(devices[0].SyncFolders) != 1 {
		t.Fatalf("devices fixture = %+v", devices)
	}
}
