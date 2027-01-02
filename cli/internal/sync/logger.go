package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"apsu/cli/internal/client"
)

const (
	MaxSyncSessions     = 15
	SessionHeaderPrefix = "=== SYNC SESSION:"
	SessionFooterPrefix = "=== END SYNC SESSION"
)

type SyncLogger struct {
	mu      sync.Mutex
	logPath string
	buffer  strings.Builder
	events  []client.SyncEvent
}

var historyFileMu sync.Mutex

func GetLogPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configDir = filepath.Join(home, ".config")
	}
	dir := filepath.Join(configDir, "apsu")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "sync_history.log"), nil
}

func NewSyncLogger(customPath string) (*SyncLogger, error) {
	path := customPath
	if path == "" {
		var err error
		path, err = GetLogPath()
		if err != nil {
			return nil, err
		}
	}
	return &SyncLogger{
		logPath: path,
	}, nil
}

func (l *SyncLogger) StartSession(deviceName string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.buffer.Reset()
	l.events = nil
	now := time.Now().Format("2006-01-02 15:04:05")
	l.buffer.WriteString(fmt.Sprintf("%s %s [Device: %s] ===\n", SessionHeaderPrefix, now, deviceName))
}

func (l *SyncLogger) Log(folder, opType, itemPath, details string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.events = append(l.events, client.SyncEvent{
		Timestamp: now,
		Folder:    folder,
		Kind:      syncEventKind(opType),
		Operation: opType,
		Path:      itemPath,
		Details:   details,
	})
	formattedTime := now.Format("15:04:05")
	if details != "" {
		l.buffer.WriteString(fmt.Sprintf("[%s] [%s] %s \"%s\" (%s)\n", formattedTime, folder, opType, itemPath, details))
	} else {
		l.buffer.WriteString(fmt.Sprintf("[%s] [%s] %s \"%s\"\n", formattedTime, folder, opType, itemPath))
	}
}

func (l *SyncLogger) LogInfo(folder, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.events = append(l.events, client.SyncEvent{
		Timestamp: now,
		Folder:    folder,
		Kind:      "info",
		Operation: "INFO",
		Details:   message,
	})
	l.buffer.WriteString(fmt.Sprintf("[%s] [%s] %s\n", now.Format("15:04:05"), folder, message))
}

func syncEventKind(operation string) string {
	switch operation {
	case "CREATE FILE":
		return "file_create"
	case "UPDATE FILE":
		return "file_update"
	case "DELETE FILE":
		return "file_delete"
	case "CREATE DIR":
		return "dir_create"
	case "DELETE DIR":
		return "dir_delete"
	case "CREATE FILE ERROR":
		return "file_create_error"
	case "UPDATE FILE ERROR":
		return "file_update_error"
	case "DELETE FILE ERROR":
		return "file_delete_error"
	case "DELETE DIR ERROR":
		return "dir_delete_error"
	case "MKCOL ERROR":
		return "dir_create_error"
	case "DELETE TEMP ERROR":
		return "temp_delete_error"
	case "INFO":
		return "info"
	default:
		return "unknown"
	}
}

func (l *SyncLogger) Events() []client.SyncEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make([]client.SyncEvent, len(l.events))
	copy(result, l.events)
	return result
}

func (l *SyncLogger) EndSession(status string, summary string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.buffer.WriteString(fmt.Sprintf("%s (%s: %s) ===\n\n", SessionFooterPrefix, status, summary))
	newSessionText := l.buffer.String()
	l.buffer.Reset()

	return l.appendAndRotate(newSessionText)
}

func (l *SyncLogger) appendAndRotate(newSessionText string) error {
	historyFileMu.Lock()
	defer historyFileMu.Unlock()

	var existingContent string
	if data, err := os.ReadFile(l.logPath); err == nil {
		existingContent = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}

	rawSessions := strings.Split(existingContent, SessionHeaderPrefix)
	var sessions []string
	for _, s := range rawSessions {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			sessions = append(sessions, SessionHeaderPrefix+s+"\n")
		}
	}

	sessions = append(sessions, newSessionText)

	if len(sessions) > MaxSyncSessions {
		sessions = sessions[len(sessions)-MaxSyncSessions:]
	}

	finalContent := strings.Join(sessions, "")
	return os.WriteFile(l.logPath, []byte(finalContent), 0600)
}
