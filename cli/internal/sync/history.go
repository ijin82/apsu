package sync

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type HistoryEvent struct {
	Timestamp string `json:"timestamp,omitempty"`
	Folder    string `json:"folder,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Operation string `json:"operation,omitempty"`
	Path      string `json:"path,omitempty"`
	Details   string `json:"details,omitempty"`
}

type HistorySession struct {
	Header     string         `json:"header"`
	Status     string         `json:"status,omitempty"`
	StatusCode string         `json:"status_code,omitempty"`
	Summary    string         `json:"summary,omitempty"`
	Lines      []string       `json:"lines"`
	Events     []HistoryEvent `json:"events,omitempty"`
}

var historyLinePattern = regexp.MustCompile(`^\[(\d{2}:\d{2}:\d{2})\] \[([^\]]*)\] (.*)$`)

var historyOperationPrefixes = []string{
	"CREATE FILE ERROR",
	"UPDATE FILE ERROR",
	"DELETE FILE ERROR",
	"DELETE DIR ERROR",
	"CREATE FILE",
	"UPDATE FILE",
	"DELETE FILE",
	"CREATE DIR",
	"DELETE DIR",
	"MKCOL ERROR",
	"DELETE TEMP ERROR",
}

func syncStatusCode(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SUCCESS", "COMPLETED":
		return "completed"
	case "WARNING":
		return "warning"
	case "FAILED":
		return "failed"
	case "SKIPPED":
		return "skipped"
	case "INTERRUPTED":
		return "interrupted"
	case "ACTIVE":
		return "active"
	default:
		return strings.ToLower(strings.TrimSpace(status))
	}
}

func parseHistoryEvent(line string) HistoryEvent {
	matches := historyLinePattern.FindStringSubmatch(line)
	if matches == nil {
		return HistoryEvent{Kind: "unknown", Details: line}
	}
	event := HistoryEvent{Timestamp: matches[1], Folder: matches[2]}
	rest := matches[3]
	for _, operation := range historyOperationPrefixes {
		if rest == operation || strings.HasPrefix(rest, operation+" ") {
			event.Kind = syncEventKind(operation)
			event.Operation = operation
			remainder := strings.TrimSpace(strings.TrimPrefix(rest, operation))
			if strings.HasPrefix(remainder, "\"") {
				if end := strings.Index(remainder[1:], "\""); end >= 0 {
					event.Path = remainder[1 : end+1]
					tail := strings.TrimSpace(remainder[end+2:])
					if strings.HasPrefix(tail, "(") && strings.HasSuffix(tail, ")") {
						event.Details = strings.TrimSpace(tail[1 : len(tail)-1])
					}
					return event
				}
			}
			event.Details = remainder
			return event
		}
	}
	event.Kind = "info"
	event.Operation = "INFO"
	event.Details = rest
	return event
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
			current.StatusCode = syncStatusCode(current.Status)
			sessions = append(sessions, *current)
			current = nil
		case current != nil && trimmed != "":
			current.Lines = append(current.Lines, trimmed)
			current.Events = append(current.Events, parseHistoryEvent(trimmed))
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
