package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSyncLoggerRotation(t *testing.T) {
	tempDir := t.TempDir()
	logPath := filepath.Join(tempDir, "sync_history.log")

	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("failed to create logger: %v", err)
	}

	// Add 20 sessions
	for i := 1; i <= 20; i++ {
		logger.StartSession(fmt.Sprintf("Device_%d", i))
		logger.Log("Music", "CREATE FILE", fmt.Sprintf("track_%d.mp3", i), "1024 bytes")
		logger.EndSession("SUCCESS", fmt.Sprintf("Session %d completed", i))
	}

	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read log: %v", err)
	}

	text := string(content)
	count := strings.Count(text, SessionHeaderPrefix)
	if count != MaxSyncSessions {
		t.Fatalf("expected exactly %d sessions, got %d", MaxSyncSessions, count)
	}

	// Verify that the oldest sessions (1 to 5) are rotated out and session 20 is present
	if strings.Contains(text, "Device_1]") {
		t.Fatalf("Device_1 should have been rotated out")
	}
	if strings.Contains(text, "Device_5]") {
		t.Fatalf("Device_5 should have been rotated out")
	}
	if !strings.Contains(text, "Device_6]") {
		t.Fatalf("Device_6 should be present")
	}
	if !strings.Contains(text, "Device_20]") {
		t.Fatalf("Device_20 should be present")
	}
}

func TestSyncLoggersKeepConcurrentSessionsSeparate(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "sync_history.log")
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			logger, err := NewSyncLogger(logPath)
			if err != nil {
				t.Errorf("NewSyncLogger() failed: %v", err)
				return
			}
			device := fmt.Sprintf("Device_%d", index)
			logger.StartSession(device)
			for j := 0; j < 10; j++ {
				logger.Log("Music", "CREATE FILE", fmt.Sprintf("%s_file_%d.txt", device, j), "")
			}
			if err := logger.EndSession("SUCCESS", "done"); err != nil {
				t.Errorf("EndSession() failed: %v", err)
			}
		}(i)
	}
	wg.Wait()

	sessions, err := ReadHistory(logPath, 10)
	if err != nil {
		t.Fatalf("ReadHistory() failed: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("ReadHistory() returned %d sessions, want 2", len(sessions))
	}
	for _, session := range sessions {
		device := ""
		if strings.Contains(session.Header, "Device_0]") {
			device = "Device_0"
		} else if strings.Contains(session.Header, "Device_1]") {
			device = "Device_1"
		}
		if device == "" {
			t.Fatalf("unexpected session header: %q", session.Header)
		}
		if len(session.Lines) != 10 {
			t.Fatalf("%s has %d lines, want 10", device, len(session.Lines))
		}
		for _, line := range session.Lines {
			if !strings.Contains(line, device+"_file_") {
				t.Fatalf("%s mixed another device's line: %q", device, line)
			}
		}
	}
}

func TestSyncLoggerEndSessionReportsUnreadableHistory(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "sync_history.log")
	logger, err := NewSyncLogger(logPath)
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "track.mp3", "")
	if err := os.Mkdir(logPath, 0700); err != nil {
		t.Fatalf("failed to create unreadable history path: %v", err)
	}
	if err := logger.EndSession("SUCCESS", "done"); err == nil {
		t.Fatal("EndSession() reported success even though the history file could not be read")
	}
}

func TestSyncLoggerSetsStructuredEventKinds(t *testing.T) {
	logger, err := NewSyncLogger(filepath.Join(t.TempDir(), "sync_history.log"))
	if err != nil {
		t.Fatalf("NewSyncLogger() failed: %v", err)
	}
	logger.StartSession("Phone")
	logger.Log("Music", "CREATE FILE", "track.mp3", "5 bytes")
	logger.Log("Music", "DELETE FILE ERROR", "old.mp3", "permission denied")
	logger.LogInfo("Music", "Removed leftover temporary upload")
	events := logger.Events()
	if len(events) != 3 {
		t.Fatalf("Events() returned %d events, want 3", len(events))
	}
	if events[0].Kind != "file_create" || events[1].Kind != "file_delete_error" || events[2].Kind != "info" {
		t.Fatalf("event kinds = %+v", events)
	}
}
