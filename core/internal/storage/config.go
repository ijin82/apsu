package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HashToken returns the hex-encoded SHA-256 hash of a bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type SharedFolder struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	IsSync bool   `json:"is_sync,omitempty"`
}

type TrustedDevice struct {
	TokenHash  string    `json:"token_hash,omitempty"`
	DeviceName string    `json:"device_name"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsed   time.Time `json:"last_used"`
}

type Config struct {
	ServerName     string                   `json:"server_name"`
	Port           int                      `json:"port"`
	Folders        []SharedFolder           `json:"folders"`
	TrustedDevices map[string]TrustedDevice `json:"trusted_devices"` // key: tokenHash
}

type Manager struct {
	mu         sync.RWMutex
	configPath string
	lastLoaded time.Time
	config     Config

	lastUsedDirty   bool
	lastUsedFlushAt time.Time
	saveCount       int
}

const lastUsedFlushInterval = 2 * time.Second

func NewManager(configDir string) (*Manager, error) {
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config dir: %w", err)
	}

	configPath := filepath.Join(configDir, "apsu_config.json")
	mgr := &Manager{
		configPath: configPath,
		config: Config{
			ServerName:     "Apsu Android",
			Port:           8484,
			Folders:        make([]SharedFolder, 0),
			TrustedDevices: make(map[string]TrustedDevice),
		},
	}
	mgr.mu.Lock()
	defer mgr.mu.Unlock()

	if err := mgr.loadLocked(); err != nil {
		// If file doesn't exist yet, save default
		if os.IsNotExist(err) {
			if saveErr := mgr.saveLocked(); saveErr != nil {
				return nil, saveErr
			}
		} else {
			return nil, err
		}
	}

	return mgr, nil
}

func (m *Manager) ConfigDir() string {
	return filepath.Dir(m.configPath)
}

func (m *Manager) loadLocked() error {
	cfg, modTime, err := loadConfigFile(m.configPath)
	if err != nil {
		backupCfg, backupModTime, backupErr := loadConfigFile(m.configPath + ".bak")
		if backupErr != nil {
			return err
		}
		cfg = backupCfg
		modTime = backupModTime
		if data, marshalErr := json.MarshalIndent(cfg, "", "  "); marshalErr == nil {
			_ = writeConfigAtomic(m.configPath, data, 0600)
		}
	}

	normalizeConfig(&cfg)
	m.config = cfg
	m.lastLoaded = modTime
	m.lastUsedDirty = false
	return nil
}

func loadConfigFile(path string) (Config, time.Time, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Config{}, time.Time{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, time.Time{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, time.Time{}, err
	}
	return cfg, fi.ModTime(), nil
}

func normalizeConfig(cfg *Config) {
	if cfg.TrustedDevices == nil {
		cfg.TrustedDevices = make(map[string]TrustedDevice)
	}
	if cfg.Folders == nil {
		cfg.Folders = make([]SharedFolder, 0)
	} else {
		for i := range cfg.Folders {
			cfg.Folders[i].Path = NormalizePath(cfg.Folders[i].Path)
		}
	}
	if cfg.Port <= 0 {
		cfg.Port = 8484
	}
	if cfg.ServerName == "" {
		cfg.ServerName = "Apsu Android"
	}
}

func (m *Manager) saveLocked() error {
	data, err := json.MarshalIndent(m.config, "", "  ")
	if err != nil {
		return err
	}
	if existing, readErr := os.ReadFile(m.configPath); readErr == nil {
		if err := writeConfigAtomic(m.configPath+".bak", existing, 0600); err != nil {
			return fmt.Errorf("failed to back up config: %w", err)
		}
	} else if !os.IsNotExist(readErr) {
		return fmt.Errorf("failed to read existing config for backup: %w", readErr)
	}
	if err := writeConfigAtomic(m.configPath, data, 0600); err != nil {
		return err
	}
	if fi, err := os.Stat(m.configPath); err == nil {
		m.lastLoaded = fi.ModTime()
	}
	m.lastUsedDirty = false
	m.lastUsedFlushAt = time.Now()
	m.saveCount++
	return nil
}

func writeConfigAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

func (m *Manager) GetConfig() Config {
	m.mu.Lock()
	if fi, err := os.Stat(m.configPath); err == nil && fi.ModTime().After(m.lastLoaded) {
		_ = m.loadLocked()
	}
	m.mu.Unlock()

	m.mu.RLock()
	defer m.mu.RUnlock()
	cfg := m.config
	cfg.Folders = make([]SharedFolder, len(m.config.Folders))
	copy(cfg.Folders, m.config.Folders)
	cfg.TrustedDevices = make(map[string]TrustedDevice)
	for k, v := range m.config.TrustedDevices {
		cfg.TrustedDevices[k] = v
	}
	return cfg
}

func (m *Manager) AddFolder(name, folderPath string) (SharedFolder, error) {
	return m.AddFolderSync(name, folderPath, false)
}

// ValidShareName reports whether the name is a single addressable DAV segment.
func ValidShareName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && name != "." && name != ".." &&
		!strings.ContainsAny(name, "/\\\x00")
}

func (m *Manager) AddFolderSync(name, folderPath string, isSync bool) (SharedFolder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !ValidShareName(name) {
		return SharedFolder{}, fmt.Errorf("invalid shared folder name %q", name)
	}
	normalized := NormalizePath(folderPath)
	if normalized == "" {
		return SharedFolder{}, fmt.Errorf("invalid empty folder path")
	}

	for _, f := range m.config.Folders {
		if f.Path == normalized || strings.EqualFold(f.Name, name) {
			return f, fmt.Errorf("folder with name '%s' or path '%s' already exists", name, normalized)
		}
	}

	id := fmt.Sprintf("f_%d", time.Now().UnixNano())
	folder := SharedFolder{
		ID:     id,
		Name:   name,
		Path:   normalized,
		IsSync: isSync,
	}
	m.config.Folders = append(m.config.Folders, folder)
	return folder, m.saveLocked()
}

func (m *Manager) RemoveFolder(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i, f := range m.config.Folders {
		if f.ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("folder not found")
	}

	m.config.Folders = append(m.config.Folders[:idx], m.config.Folders[idx+1:]...)
	return m.saveLocked()
}

func (m *Manager) AddTrustedDevice(token, deviceName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	h := HashToken(token)
	m.config.TrustedDevices[h] = TrustedDevice{
		TokenHash:  h,
		DeviceName: deviceName,
		CreatedAt:  now,
		LastUsed:   now,
	}
	return m.saveLocked()
}

func (m *Manager) UpdateDeviceLastUsed(tokenOrHash string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := tokenOrHash
	if dev, ok := m.config.TrustedDevices[key]; ok {
		dev.LastUsed = time.Now()
		m.config.TrustedDevices[key] = dev
	} else {
		h := HashToken(tokenOrHash)
		if dev, ok := m.config.TrustedDevices[h]; ok {
			dev.LastUsed = time.Now()
			m.config.TrustedDevices[h] = dev
		} else {
			return
		}
	}
	m.lastUsedDirty = true
	if time.Since(m.lastUsedFlushAt) >= lastUsedFlushInterval {
		if err := m.saveLocked(); err != nil {
			fmt.Printf("failed to persist device last-used time: %v\n", err)
		}
	}
}

// Flush persists pending last-used timestamps. Call on server shutdown.
func (m *Manager) Flush() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.lastUsedDirty {
		return nil
	}
	return m.saveLocked()
}

func (m *Manager) RevokeDevice(tokenOrHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Android can edit the configuration while the native engine is stopped.
	// Use the current file even when the filesystem reports the same mtime.
	previous := m.config
	cfg, _, err := loadConfigFile(m.configPath)
	if err != nil {
		return fmt.Errorf("load current configuration before revoking device: %w", err)
	}
	normalizeConfig(&cfg)
	for key, device := range cfg.TrustedDevices {
		if cached, ok := previous.TrustedDevices[key]; ok && cached.LastUsed.After(device.LastUsed) {
			device.LastUsed = cached.LastUsed
			cfg.TrustedDevices[key] = device
		}
	}
	m.config = cfg
	delete(m.config.TrustedDevices, tokenOrHash)
	delete(m.config.TrustedDevices, HashToken(tokenOrHash))
	if err := m.saveLocked(); err != nil {
		m.config = previous
		return err
	}
	return nil
}

func (m *Manager) SetServerSettings(name string, port int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if name != "" {
		m.config.ServerName = name
	}
	if port > 0 {
		m.config.Port = port
	}
	return m.saveLocked()
}
