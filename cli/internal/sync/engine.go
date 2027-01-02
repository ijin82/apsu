package sync

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"apsu/cli/internal/client"
	"apsu/cli/internal/keyring"
)

type SyncStats struct {
	CreatedCount int
	UpdatedCount int
	DeletedCount int
	SkippedCount int
	ErrorCount   int
	TotalOps     int
	ProcessedOps int
	Duration     time.Duration
}

type SyncEngine struct {
	logger            *SyncLogger
	AllowMassDeletion bool
	ReportProgress    bool
}

func NewSyncEngine(logger *SyncLogger) *SyncEngine {
	return &SyncEngine{
		logger: logger,
	}
}

func NewSyncEngineWithProgress(logger *SyncLogger) *SyncEngine {
	engine := NewSyncEngine(logger)
	engine.ReportProgress = true
	return engine
}

type SyncProgressFunc func(item string, stats SyncStats, force bool)

type syncProgressReporter struct {
	ip         string
	port       int
	tlsPort    int
	certFP     string
	token      string
	sessionID  string
	lastSent   time.Time
	logger     *SyncLogger
	sentEvents int
}

func (p *syncProgressReporter) update(folder, item string, total SyncStats, force bool) {
	if !force && time.Since(p.lastSent) < 500*time.Millisecond {
		return
	}
	update := client.SyncSessionUpdate{
		SessionID:    p.sessionID,
		Folder:       &folder,
		CurrentItem:  &item,
		Created:      &total.CreatedCount,
		Updated:      &total.UpdatedCount,
		Deleted:      &total.DeletedCount,
		Skipped:      &total.SkippedCount,
		Errors:       &total.ErrorCount,
		TotalOps:     &total.TotalOps,
		ProcessedOps: &total.ProcessedOps,
	}
	if p.logger != nil {
		events := p.logger.Events()
		if len(events) > p.sentEvents {
			update.Events = events[p.sentEvents:]
		}
	}
	if err := client.UpdateSyncSessionSecure(p.ip, p.port, p.tlsPort, p.certFP, p.token, update); err == nil {
		p.lastSent = time.Now()
		if p.logger != nil {
			p.sentEvents = len(p.logger.Events())
		}
	}
}

func (p *syncProgressReporter) finish(status, summary, errMsg string, total SyncStats) {
	update := client.SyncSessionUpdate{
		SessionID:    p.sessionID,
		Status:       &status,
		Summary:      &summary,
		Error:        &errMsg,
		Created:      &total.CreatedCount,
		Updated:      &total.UpdatedCount,
		Deleted:      &total.DeletedCount,
		Skipped:      &total.SkippedCount,
		Errors:       &total.ErrorCount,
		TotalOps:     &total.TotalOps,
		ProcessedOps: &total.ProcessedOps,
	}
	if p.logger != nil {
		events := p.logger.Events()
		if len(events) > p.sentEvents {
			update.Events = events[p.sentEvents:]
		}
	}
	if err := client.FinishSyncSessionSecure(p.ip, p.port, p.tlsPort, p.certFP, p.token, update); err != nil && p.logger != nil {
		p.logger.LogInfo("Sync session", fmt.Sprintf("Failed to report session completion: %v", err))
	}
}

// ProtectedSyncPathPolicy is the client-safe description of paths that cannot be
// used as sync sources. The daemon exposes it over D-Bus so the GNOME extension
// and the engine validate against the same rules.
type ProtectedSyncPathPolicy struct {
	SystemRoots        []string `json:"system_roots"`
	ExactPaths         []string `json:"exact_paths"`
	SensitiveHomePaths []string `json:"sensitive_home_paths"`
	HomeDir            string   `json:"home_dir,omitempty"`
	HomeParent         string   `json:"home_parent,omitempty"`
}

var protectedSystemRoots = []string{
	"/etc", "/usr", "/var", "/bin", "/sbin", "/boot", "/root",
	"/sys", "/proc", "/dev", "/run", "/lost+found",
}

var sensitiveHomeEntries = []string{
	".ssh", ".gnupg", ".config", ".local", ".password-store", ".pki",
}

// GetProtectedSyncPathPolicy returns the current protected-path policy for the
// daemon's user. The list is derived from one place so all clients agree.
func GetProtectedSyncPathPolicy() ProtectedSyncPathPolicy {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = ""
	}
	return protectedSyncPathPolicyForHome(homeDir)
}

func protectedSyncPathPolicyForHome(homeDir string) ProtectedSyncPathPolicy {
	cleanHome := ""
	if homeDir != "" {
		cleanHome = filepath.Clean(homeDir)
	}
	// /tmp itself is protected, but temp subdirectories are valid sync sources
	// (and are used heavily by test suites).
	exactPaths := []string{"/", "/home", "/tmp"}
	sensitivePaths := make([]string, 0, len(sensitiveHomeEntries))
	if cleanHome != "" {
		exactPaths = append(exactPaths, cleanHome)
		for _, entry := range sensitiveHomeEntries {
			sensitivePaths = append(sensitivePaths, filepath.Join(cleanHome, entry))
		}
	}
	return ProtectedSyncPathPolicy{
		SystemRoots:        append([]string(nil), protectedSystemRoots...),
		ExactPaths:         exactPaths,
		SensitiveHomePaths: sensitivePaths,
		HomeDir:            cleanHome,
		HomeParent:         "/home",
	}
}

// IsProtectedPath checks whether a directory is a protected system path, the
// current user's entire home directory, or another user's home subtree.
func IsProtectedPath(path string) (bool, string) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = ""
	}
	return isProtectedPath(path, homeDir)
}

func isProtectedPath(path, homeDir string) (bool, string) {
	clean := filepath.Clean(path)
	policy := protectedSyncPathPolicyForHome(homeDir)

	for _, exact := range policy.ExactPaths {
		if clean == exact {
			return true, fmt.Sprintf("'%s' is a protected path and cannot be used as a sync source", clean)
		}
	}
	for _, root := range policy.SystemRoots {
		if isSameOrUnder(clean, root) {
			return true, fmt.Sprintf("'%s' is inside protected system directory '%s'", clean, root)
		}
	}
	for _, root := range policy.SensitiveHomePaths {
		if isSameOrUnder(clean, root) {
			return true, fmt.Sprintf("'%s' is inside protected user security directory '%s'", clean, root)
		}
	}
	if policy.HomeParent != "" && isSameOrUnder(clean, policy.HomeParent) {
		if policy.HomeDir != "" && isSameOrUnder(clean, policy.HomeDir) {
			return false, ""
		}
		return true, fmt.Sprintf("'%s' is inside another user's home directory", clean)
	}
	return false, ""
}

func isSameOrUnder(path, root string) bool {
	if path == root {
		return true
	}
	return strings.HasPrefix(path, root+string(filepath.Separator))
}

// SyncDevice synchronizes all configured syncable folders for a given device.
func (e *SyncEngine) SyncDevice(deviceName, ip string, port int, token string) (SyncStats, string, error) {
	startTime := time.Now()
	var totalStats SyncStats
	sessionID := fmt.Sprintf("sync-%d-%d", startTime.UnixNano(), os.Getpid())
	stored, _ := keyring.LookupDevice(deviceName, ip)
	tlsPort, certFP := stored.TLSPort, stored.CertFingerprint
	var reporter *syncProgressReporter
	if e.ReportProgress {
		reporter = &syncProgressReporter{ip: ip, port: port, tlsPort: tlsPort, certFP: certFP, token: token, sessionID: sessionID, logger: e.logger}
		if err := client.StartSyncSessionSecure(ip, port, tlsPort, certFP, token, sessionID, deviceName); err != nil && e.logger != nil {
			e.logger.LogInfo("Sync session", fmt.Sprintf("Failed to report session start: %v", err))
		}
	}

	if e.logger != nil {
		e.logger.StartSession(deviceName)
	}

	info, err := client.FetchServerInfoSecure(ip, port, tlsPort, certFP)
	if err != nil {
		if e.logger != nil {
			_ = e.logger.EndSession("FAILED", fmt.Sprintf("Failed to fetch device info: %v", err))
		}
		if reporter != nil {
			reporter.finish("failed", "", fmt.Sprintf("failed to fetch device info: %v", err), totalStats)
		}
		return totalStats, "", fmt.Errorf("failed to fetch device info from %s:%d: %w", ip, port, err)
	}

	// Filter syncable folders
	var syncFolders []client.RemoteFolder
	var syncFolderNames []string
	for _, f := range info.Folders {
		if f.IsSync {
			syncFolders = append(syncFolders, f)
			syncFolderNames = append(syncFolderNames, f.Name)
		}
	}

	if len(syncFolders) == 0 {
		msg := "No syncable folders found on phone"
		if e.logger != nil {
			_ = e.logger.EndSession("SKIPPED", msg)
		}
		if reporter != nil {
			reporter.finish("skipped", msg, "", totalStats)
		}
		return totalStats, msg, nil
	}

	// Ensure any unmapped folders have template entries in config
	_ = keyring.EnsureSyncFoldersInConfig(deviceName, syncFolderNames)
	mappings := keyring.GetSyncMappings(deviceName)

	var summaries []string
	hadError := false

	for _, rf := range syncFolders {
		localPath := mappings[rf.Name]
		if localPath == "" {
			if e.logger != nil {
				e.logger.LogInfo(rf.Name, "SKIPPED: No local source folder configured in client_config.json")
			}
			totalStats.SkippedCount++
			continue
		}

		cleanLocal := filepath.Clean(localPath)
		if protected, reason := IsProtectedPath(cleanLocal); protected {
			if e.logger != nil {
				e.logger.LogInfo(rf.Name, fmt.Sprintf("REFUSED: %s and cannot be mapped as sync source", reason))
			}
			totalStats.SkippedCount++
			continue
		}

		resolvedLocal, err := resolveSyncRoot(cleanLocal)
		if err != nil {
			if e.logger != nil {
				e.logger.LogInfo(rf.Name, fmt.Sprintf("SKIPPED: %v", err))
			}
			totalStats.SkippedCount++
			continue
		}
		if protected, reason := IsProtectedPath(resolvedLocal); protected {
			if e.logger != nil {
				e.logger.LogInfo(rf.Name, fmt.Sprintf("REFUSED: %s and cannot be mapped as sync source (resolved from '%s')", reason, cleanLocal))
			}
			totalStats.SkippedCount++
			continue
		}

		baseStats := totalStats
		var progress SyncProgressFunc
		if reporter != nil {
			progress = func(item string, folderStats SyncStats, force bool) {
				combined := baseStats
				combined.CreatedCount += folderStats.CreatedCount
				combined.UpdatedCount += folderStats.UpdatedCount
				combined.DeletedCount += folderStats.DeletedCount
				combined.SkippedCount += folderStats.SkippedCount
				combined.ErrorCount += folderStats.ErrorCount
				combined.TotalOps += folderStats.TotalOps
				combined.ProcessedOps += folderStats.ProcessedOps
				reporter.update(rf.Name, item, combined, force)
			}
			progress("", SyncStats{}, true)
		}
		stats, folderErr := e.syncSingleFolder(deviceName, ip, port, tlsPort, certFP, token, rf.Name, resolvedLocal, cleanLocal, progress)
		totalStats.CreatedCount += stats.CreatedCount
		totalStats.UpdatedCount += stats.UpdatedCount
		totalStats.DeletedCount += stats.DeletedCount
		totalStats.ErrorCount += stats.ErrorCount
		totalStats.TotalOps += stats.TotalOps
		totalStats.ProcessedOps += stats.ProcessedOps

		if folderErr != nil {
			hadError = true
			summaries = append(summaries, fmt.Sprintf("%s (Error: %v)", rf.Name, folderErr))
			if progress != nil {
				progress("", stats, true)
			}
			if !client.Ping(ip, port) {
				break
			}
		} else {
			summaries = append(summaries, fmt.Sprintf("%s (+%d ~%d -%d)", rf.Name, stats.CreatedCount, stats.UpdatedCount, stats.DeletedCount))
			if progress != nil {
				progress("", stats, true)
			}
		}
	}

	totalStats.Duration = time.Since(startTime)
	detailStr := ""
	if len(summaries) > 0 {
		detailStr = " [" + strings.Join(summaries, ", ") + "]"
	}
	summaryMsg := fmt.Sprintf("%d created, %d updated, %d deleted, %d skipped%s (%s)",
		totalStats.CreatedCount, totalStats.UpdatedCount, totalStats.DeletedCount, totalStats.SkippedCount, detailStr, totalStats.Duration.Round(10*time.Millisecond))

	status := "SUCCESS"
	if totalStats.ErrorCount > 0 {
		status = "WARNING"
	}

	if e.logger != nil {
		_ = e.logger.EndSession(status, summaryMsg)
	}
	if reporter != nil {
		sessionStatus := "completed"
		if totalStats.ErrorCount > 0 || hadError {
			sessionStatus = "warning"
		}
		reporter.finish(sessionStatus, summaryMsg, "", totalStats)
	}

	return totalStats, summaryMsg, nil
}

func resolveSyncRoot(localPath string) (string, error) {
	resolved, err := filepath.EvalSymlinks(localPath)
	if err != nil {
		return "", fmt.Errorf("local folder '%s' cannot be resolved: %w", localPath, err)
	}
	resolved = filepath.Clean(resolved)

	fi, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("local folder '%s' cannot be accessed: %w", localPath, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("local folder '%s' is not a directory (resolved: '%s')", localPath, resolved)
	}
	dir, err := os.Open(resolved)
	if err != nil {
		return "", fmt.Errorf("local folder '%s' cannot be read: %w", localPath, err)
	}
	defer dir.Close()
	if _, err := dir.Readdirnames(1); err != nil && err != io.EOF {
		return "", fmt.Errorf("local folder '%s' cannot be read: %w", localPath, err)
	}
	return resolved, nil
}

func isPathWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

func scanLocalTree(root string, logger *SyncLogger, remoteFolder string) (map[string]fs.FileInfo, map[string]bool, error) {
	localFiles := make(map[string]fs.FileInfo)
	localDirs := make(map[string]bool)

	var walk func(absDir, relDir string, ancestors map[string]bool) error
	walk = func(absDir, relDir string, ancestors map[string]bool) error {
		realDir, err := filepath.EvalSymlinks(absDir)
		if err != nil {
			return fmt.Errorf("cannot resolve directory '%s': %w", absDir, err)
		}
		realDir = filepath.Clean(realDir)
		if ancestors[realDir] {
			if logger != nil {
				logger.LogInfo(remoteFolder, fmt.Sprintf("SKIPPED: Symlink cycle at '%s'", relDir))
			}
			return nil
		}
		if relDir != "" {
			localDirs[relDir] = true
		}
		ancestors[realDir] = true
		defer delete(ancestors, realDir)

		entries, err := os.ReadDir(absDir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			rel := entry.Name()
			if relDir != "" {
				rel = filepath.Join(relDir, entry.Name())
			}
			relSlash := filepath.ToSlash(rel)
			abs := filepath.Join(absDir, entry.Name())

			if entry.IsDir() {
				if err := walk(abs, relSlash, ancestors); err != nil {
					return err
				}
				continue
			}

			if entry.Type()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(abs)
				if err != nil {
					if logger != nil {
						logger.LogInfo(remoteFolder, fmt.Sprintf("SKIPPED: Broken symlink '%s'", relSlash))
					}
					continue
				}
				resolved = filepath.Clean(resolved)
				if !isPathWithin(root, resolved) {
					if logger != nil {
						logger.LogInfo(remoteFolder, fmt.Sprintf("SKIPPED: Symlink '%s' points outside source folder (%s)", relSlash, resolved))
					}
					continue
				}
				info, err := os.Stat(resolved)
				if err != nil {
					if logger != nil {
						logger.LogInfo(remoteFolder, fmt.Sprintf("SKIPPED: Broken symlink '%s'", relSlash))
					}
					continue
				}
				if info.IsDir() {
					if err := walk(resolved, relSlash, ancestors); err != nil {
						return err
					}
					continue
				}
				localFiles[relSlash] = info
				continue
			}

			info, err := entry.Info()
			if err != nil {
				if logger != nil {
					logger.LogInfo(remoteFolder, fmt.Sprintf("SKIPPED: Cannot read metadata for '%s': %v", relSlash, err))
				}
				continue
			}
			localFiles[relSlash] = info
		}
		return nil
	}

	if err := walk(root, "", make(map[string]bool)); err != nil {
		return nil, nil, err
	}
	return localFiles, localDirs, nil
}

func (e *SyncEngine) syncSingleFolder(deviceName, ip string, port, tlsPort int, certFP, token string, remoteFolder, localRoot, displayRoot string, progress SyncProgressFunc) (SyncStats, error) {
	var stats SyncStats

	if e.logger != nil {
		source := displayRoot
		if displayRoot != localRoot {
			source = fmt.Sprintf("%s (resolved: %s)", displayRoot, localRoot)
		}
		e.logger.LogInfo(remoteFolder, fmt.Sprintf("Source: %s -> Target: %s", source, remoteFolder))
	}
	if progress != nil {
		progress("", stats, true)
	}

	// 1. Scan local tree
	localFiles, localDirs, err := scanLocalTree(localRoot, e.logger, remoteFolder)
	if err != nil {
		if e.logger != nil {
			e.logger.LogInfo(remoteFolder, fmt.Sprintf("Error scanning local directory: %v", err))
		}
		return stats, err
	}

	// 2. Fetch remote tree
	remoteItems, err := client.ListRemoteTreeSecure(ip, port, tlsPort, certFP, token, remoteFolder)
	if err != nil {
		if e.logger != nil {
			e.logger.LogInfo(remoteFolder, fmt.Sprintf("Error fetching remote folder '%s': %v", remoteFolder, err))
		}
		return stats, err
	}

	remoteFiles := make(map[string]client.RemoteFileInfo)
	remoteDirs := make(map[string]bool)
	for rel, item := range remoteItems {
		if item.IsDir {
			remoteDirs[rel] = true
		} else {
			remoteFiles[rel] = item
		}
	}

	// Remove leftovers from interrupted atomic uploads before counting
	// deletions, so a crashed transfer cannot trip the mass-deletion guard.
	for rel := range remoteFiles {
		if !client.IsAtomicUploadTemp(rel) {
			continue
		}
		if err := client.DeleteRemoteSecure(ip, port, tlsPort, certFP, token, remoteFolder+"/"+rel); err != nil {
			if e.logger != nil {
				e.logger.Log(remoteFolder, "DELETE TEMP ERROR", rel, err.Error())
			}
			continue
		}
		delete(remoteFiles, rel)
		if e.logger != nil {
			e.logger.LogInfo(remoteFolder, fmt.Sprintf("Removed leftover temporary upload: %s", rel))
		}
	}

	totalOps := 0
	for d := range localDirs {
		if !remoteDirs[d] {
			totalOps++
		}
	}
	for rel, localFi := range localFiles {
		remFi, exists := remoteFiles[rel]
		if !exists || remFi.Size != localFi.Size() || localFi.ModTime().After(remFi.ModTime.Add(2*time.Second)) {
			totalOps++
		}
	}
	for rel := range remoteFiles {
		if _, exists := localFiles[rel]; !exists {
			totalOps++
		}
	}
	for d := range remoteDirs {
		if !localDirs[d] {
			totalOps++
		}
	}
	stats.TotalOps = totalOps
	processedOps := 0
	if progress != nil {
		progress("", stats, true)
	}

	// 3. Create missing directories on remote
	// Sort directory keys to ensure parent directories are created first
	sortedDirs := make([]string, 0, len(localDirs))
	for d := range localDirs {
		sortedDirs = append(sortedDirs, d)
	}
	sort.Strings(sortedDirs)

	for _, d := range sortedDirs {
		if !remoteDirs[d] {
			remoteDirPath := remoteFolder + "/" + d
			if err := client.MkcolRemoteSecure(ip, port, tlsPort, certFP, token, remoteDirPath); err != nil {
				stats.ErrorCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, "MKCOL ERROR", d, err.Error())
				}
			} else {
				remoteDirs[d] = true
				if e.logger != nil {
					e.logger.Log(remoteFolder, "CREATE DIR", d, "")
				}
			}
			processedOps++
			stats.ProcessedOps = processedOps
			if progress != nil {
				progress(d, stats, false)
			}
		}
	}

	// 4. Upload missing or changed files
	for rel, localFi := range localFiles {
		remFi, exists := remoteFiles[rel]
		needsUpload := false
		opType := "CREATE FILE"

		if !exists {
			needsUpload = true
			opType = "CREATE FILE"
		} else if remFi.Size != localFi.Size() || localFi.ModTime().After(remFi.ModTime.Add(2*time.Second)) {
			needsUpload = true
			opType = "UPDATE FILE"
		}

		if needsUpload {
			localFilePath := filepath.Join(localRoot, filepath.FromSlash(rel))
			remoteFilePath := remoteFolder + "/" + rel

			if err := client.UploadFileAtomicSecure(ip, port, tlsPort, certFP, token, remoteFilePath, localFilePath); err != nil {
				stats.ErrorCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, opType+" ERROR", rel, err.Error())
				}
				processedOps++
				stats.ProcessedOps = processedOps
				if progress != nil {
					progress(rel, stats, false)
				}
				// If device became unreachable (connection refused, timeout, network error), abort immediately
				if !client.Ping(ip, port) {
					if e.logger != nil {
						e.logger.LogInfo(remoteFolder, "ABORTING: Connection to device lost during upload")
					}
					return stats, fmt.Errorf("connection to device lost: %w", err)
				}
			} else {
				if opType == "CREATE FILE" {
					stats.CreatedCount++
				} else {
					stats.UpdatedCount++
				}
				if e.logger != nil {
					e.logger.Log(remoteFolder, opType, rel, fmt.Sprintf("%d bytes", localFi.Size()))
				}
				processedOps++
				stats.ProcessedOps = processedOps
				if progress != nil {
					progress(rel, stats, false)
				}
			}
		}
	}

	// 5. Safety checks before remote deletion:
	// Do not remove the previous tree when the receiving server did not accept
	// the replacements (for example, when it lacks the atomic upload endpoint).
	if stats.ErrorCount > 0 {
		return stats, fmt.Errorf("deletions aborted because not all changes could be uploaded")
	}
	// Prevent accidental wiping of remote files if local folder is empty or mass deletion occurs
	filesToDelete := 0
	for rel := range remoteFiles {
		if _, exists := localFiles[rel]; !exists {
			filesToDelete++
		}
	}
	dirsToDelete := 0
	for rel := range remoteDirs {
		if !localDirs[rel] {
			dirsToDelete++
		}
	}

	if !e.AllowMassDeletion {
		// Safety rule 1: If local directory is completely empty but remote has files/dirs, abort deletion!
		if len(localFiles) == 0 && len(localDirs) == 0 && (len(remoteFiles) > 0 || len(remoteDirs) > 0) {
			errMsg := fmt.Sprintf("ABORTED: Local folder '%s' is empty while remote folder has %d files and %d dirs; deletions aborted to prevent data loss", localRoot, len(remoteFiles), len(remoteDirs))
			if e.logger != nil {
				e.logger.LogInfo(remoteFolder, errMsg)
			}
			stats.ProcessedOps = processedOps
			return stats, fmt.Errorf("%s", errMsg)
		}

		// Safety rule 2: If sync would delete more than 50% of remote files and
		// directories (when the remote tree has at least 5 entries), abort.
		totalRemote := len(remoteFiles) + len(remoteDirs)
		totalToDelete := filesToDelete + dirsToDelete
		if totalRemote >= 5 && float64(totalToDelete)/float64(totalRemote) > 0.5 {
			errMsg := fmt.Sprintf("ABORTED: Sync would delete %d of %d remote files/directories (>50%%); deletions aborted for safety", totalToDelete, totalRemote)
			if e.logger != nil {
				e.logger.LogInfo(remoteFolder, errMsg)
			}
			stats.ProcessedOps = processedOps
			return stats, fmt.Errorf("%s", errMsg)
		}
	}

	// 6. Delete remote files that do not exist locally
	for rel := range remoteFiles {
		if _, exists := localFiles[rel]; !exists {
			remoteFilePath := remoteFolder + "/" + rel
			if err := client.DeleteRemoteSecure(ip, port, tlsPort, certFP, token, remoteFilePath); err != nil {
				stats.ErrorCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, "DELETE FILE ERROR", rel, err.Error())
				}
			} else {
				stats.DeletedCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, "DELETE FILE", rel, "")
				}
			}
			processedOps++
			stats.ProcessedOps = processedOps
			if progress != nil {
				progress(rel, stats, false)
			}
		}
	}

	// 7. Delete remote directories that do not exist locally
	// Sort in reverse order so children directories are deleted before parents
	sortedRemoteDirs := make([]string, 0, len(remoteDirs))
	for d := range remoteDirs {
		sortedRemoteDirs = append(sortedRemoteDirs, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(sortedRemoteDirs)))

	for _, d := range sortedRemoteDirs {
		if !localDirs[d] {
			remoteDirPath := remoteFolder + "/" + d
			if err := client.DeleteRemoteSecure(ip, port, tlsPort, certFP, token, remoteDirPath); err != nil {
				stats.ErrorCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, "DELETE DIR ERROR", d, err.Error())
				}
			} else {
				stats.DeletedCount++
				if e.logger != nil {
					e.logger.Log(remoteFolder, "DELETE DIR", d, "")
				}
			}
			processedOps++
			stats.ProcessedOps = processedOps
			if progress != nil {
				progress(d, stats, false)
			}
		}
	}

	if progress != nil {
		stats.ProcessedOps = processedOps
		progress("", stats, true)
	}
	return stats, nil
}
