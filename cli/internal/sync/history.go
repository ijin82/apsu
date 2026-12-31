package sync

import (
	"fmt"
	"os"
	"strings"
)

type HistorySession struct {
	Header  string   `json:"header"`
	Status  string   `json:"status,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Lines   []string `json:"lines"`
}

// ReadHistory parses the human-readable sync_history.log into the most recent
// sessions, newest first. Missing log files return an empty history.
func ReadHistory(logPath string, limit int) ([]HistorySession, error) {
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []HistorySession{}, nil
		}
		return nil, err
	}

	sessions := make([]HistorySession, 0)
	var current *HistorySession
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, SessionHeaderPrefix):
			if current != nil {
				sessions = append(sessions, *current)
			}
			header := strings.TrimSpace(strings.TrimPrefix(trimmed, SessionHeaderPrefix))
			header = strings.TrimSpace(strings.TrimSuffix(header, "==="))
			current = &HistorySession{Header: header}
		case current != nil && strings.HasPrefix(trimmed, SessionFooterPrefix):
			footer := strings.TrimSpace(strings.TrimPrefix(trimmed, SessionFooterPrefix))
			footer = strings.TrimSpace(strings.TrimSuffix(footer, "==="))
			footer = strings.TrimSpace(strings.TrimPrefix(footer, "("))
			footer = strings.TrimSpace(strings.TrimSuffix(footer, ")"))
			if idx := strings.Index(footer, ":"); idx >= 0 {
				current.Status = strings.TrimSpace(footer[:idx])
				current.Summary = strings.TrimSpace(footer[idx+1:])
			} else {
				current.Status = footer
			}
			sessions = append(sessions, *current)
			current = nil
		case current != nil && trimmed != "":
			current.Lines = append(current.Lines, trimmed)
		}
	}
	if current != nil {
		sessions = append(sessions, *current)
	}

	if limit > 0 && len(sessions) > limit {
		sessions = sessions[len(sessions)-limit:]
	}
	for left, right := 0, len(sessions)-1; left < right; left, right = left+1, right-1 {
		sessions[left], sessions[right] = sessions[right], sessions[left]
	}
	return sessions, nil
}

// ClearHistory removes all desktop sync sessions by truncating the history log.
// Missing logs are treated as already clear.
func ClearHistory(logPath string) error {
	if logPath == "" {
		return fmt.Errorf("sync history path is required")
	}
	if err := os.Truncate(logPath, 0); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
