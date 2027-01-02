package storage

import (
	"net/url"
	"path/filepath"
	"strings"
)

// NormalizePath converts Android SAF content URIs (e.g. content://.../primary%3ADCIM)
// into standard POSIX paths (/storage/emulated/0/DCIM) accessible via MANAGE_EXTERNAL_STORAGE.
func NormalizePath(input string) string {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return ""
	}

	// Android document IDs can be passed without a content:// wrapper (for
	// example "primary:DCIM", "home:Documents", or "1234-5678:Folder"). Handle
	// them before URL parsing, which would otherwise treat the volume as a scheme.
	if mapped, ok := resolveDocumentRoot(raw); ok {
		return mapped
	}

	// Try URL parsing
	var pathStr string
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
		pathStr = u.Path
		// If URI is content://com.android.externalstorage.documents/tree/primary%3ADCIM
		if strings.Contains(raw, "tree/") {
			parts := strings.Split(raw, "tree/")
			if len(parts) > 1 {
				pathStr = parts[1]
			}
		} else if strings.Contains(raw, "document/") {
			parts := strings.Split(raw, "document/")
			if len(parts) > 1 {
				pathStr = parts[1]
			}
		}
	} else {
		pathStr = raw
	}

	// Decode URL escapes (e.g. %3A -> :, %20 -> space)
	if decoded, err := url.PathUnescape(pathStr); err == nil {
		pathStr = decoded
	}

	if mapped, ok := resolveDocumentRoot(pathStr); ok {
		return mapped
	}

	if strings.HasPrefix(pathStr, "/tree/") || strings.HasPrefix(pathStr, "/document/") {
		sub := strings.TrimPrefix(strings.TrimPrefix(pathStr, "/tree/"), "/document/")
		if mapped, ok := resolveDocumentRoot(sub); ok {
			return mapped
		}
	}

	// Clean standard file path
	clean := filepath.Clean(pathStr)
	return clean
}

func resolveDocumentRoot(value string) (string, bool) {
	idx := strings.Index(value, ":")
	if idx <= 0 {
		return "", false
	}
	volume := value[:idx]
	if strings.Contains(volume, "/") {
		return "", false
	}
	sub := strings.TrimPrefix(value[idx+1:], "/")
	switch strings.ToLower(volume) {
	case "primary":
		return filepath.Clean(filepath.Join("/storage/emulated/0", sub)), true
	case "home":
		return filepath.Clean(filepath.Join("/storage/emulated/0/Documents", sub)), true
	}
	if !isSDVolumeID(volume) {
		return "", false
	}
	return filepath.Clean(filepath.Join("/storage", volume, sub)), true
}

func isSDVolumeID(value string) bool {
	if len(value) != 9 || value[4] != '-' {
		return false
	}
	for i, c := range value {
		if i == 4 {
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
