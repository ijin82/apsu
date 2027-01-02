package dbus

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"apsu/cli/internal/client"
	"apsu/cli/internal/discovery"
	"apsu/cli/internal/keyring"
	"apsu/cli/internal/mount"
	apsusync "apsu/cli/internal/sync"
	godbus "github.com/godbus/dbus/v5"
)

const (
	InterfaceName = "org.apsu.Daemon"
	ObjectPath    = "/org/apsu/Daemon"
)

var (
	discoveryScan     = discovery.Scan
	discoveryScanMDNS = discovery.ScanMDNS
)

type DeviceStatus struct {
	Name            string   `json:"name"`
	IP              string   `json:"ip"`
	Port            int      `json:"port"`
	IsOnline        bool     `json:"isOnline"`
	IsMounted       bool     `json:"isMounted"`
	IsPaired        bool     `json:"isPaired"`
	HasSyncFolders  bool     `json:"hasSyncFolders"`
	SyncFolders     []string `json:"syncFolders,omitempty"`
	IsSyncing       bool     `json:"isSyncing"`
	LastSeen        string   `json:"lastSeen,omitempty"`
	ConnectionState string   `json:"connectionState,omitempty"`
}

type DaemonService struct {
	mu              sync.RWMutex
	conn            *godbus.Conn
	mounter         mount.Mounter
	phoneFound      bool
	phoneName       string
	phoneIP         string
	phonePort       int
	isMounted       bool
	devices         map[string]DeviceStatus // key: IP
	syncingDevices  map[string]bool         // key: deviceName
	manualUnmounted map[string]bool         // key: IP, remembers manual unmount for the active session
	offlineFailures map[string]int          // key: IP, consecutive offline / ping failures before force-unmount
	lastSeen        map[string]time.Time    // key: IP, last successful contact
	nextProbe       map[string]time.Time    // key: IP, earliest next probe after consecutive failures
	stopChan        chan struct{}
}

func NewDaemonService(conn *godbus.Conn) *DaemonService {
	return &DaemonService{
		conn:            conn,
		mounter:         mount.GetMounter(),
		devices:         make(map[string]DeviceStatus),
		syncingDevices:  make(map[string]bool),
		manualUnmounted: make(map[string]bool),
		offlineFailures: make(map[string]int),
		lastSeen:        make(map[string]time.Time),
		nextProbe:       make(map[string]time.Time),
		stopChan:        make(chan struct{}),
	}
}

// GetStatus returns the status of the primary/last active device for backward compatibility.
func (d *DaemonService) GetStatus() (bool, string, string, int, bool, *godbus.Error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.phoneFound, d.phoneName, d.phoneIP, d.phonePort, d.isMounted, nil
}

// GetDevicesJSON returns the complete list of discovered and paired devices as a JSON string.
func (d *DaemonService) GetDevicesJSON() (string, *godbus.Error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	list := make([]DeviceStatus, 0)
	for _, dev := range d.devices {
		list = append(list, dev)
	}

	bytes, err := json.Marshal(list)
	if err != nil {
		return "", godbus.NewError("org.apsu.Error.Marshal", []interface{}{err.Error()})
	}
	return string(bytes), nil
}

func (d *DaemonService) Pair(pin string, ip string, port int) (bool, string, string, *godbus.Error) {
	d.mu.RLock()
	targetIP := ip
	targetPort := port
	phoneIP := d.phoneIP
	phonePort := d.phonePort
	d.mu.RUnlock()
	if targetIP == "" {
		if phoneIP != "" {
			targetIP = phoneIP
			targetPort = phonePort
		} else {
			cfg, cfgErr := keyring.LoadConfig()
			if cfgErr != nil && !os.IsNotExist(cfgErr) {
				fmt.Printf("Failed to load client config: %v\n", cfgErr)
			}
			if cfg.LastServerIP != "" && client.Ping(cfg.LastServerIP, cfg.LastServerPort) {
				targetIP = cfg.LastServerIP
				targetPort = cfg.LastServerPort
			} else {
				devices, _ := discovery.Scan(3 * time.Second)
				if len(devices) > 0 {
					targetIP = devices[0].IP
					targetPort = devices[0].Port
				}
			}
		}
	}
	if targetIP == "" {
		return false, "", "No phone found on Wi-Fi. Make sure Apsu is running.", nil
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}

	token, serverName, tlsPort, certFP, err := client.PairSecure(targetIP, targetPort, pin, "")
	if err != nil {
		return false, "", err.Error(), nil
	}

	if err := keyring.UpdatePairedDeviceSecure(serverName, targetIP, targetPort, tlsPort, certFP, token); err != nil {
		return false, "", err.Error(), nil
	}

	d.mu.Lock()
	d.phoneFound = true
	d.phoneName = serverName
	d.phoneIP = targetIP
	d.phonePort = targetPort
	d.devices[targetIP] = DeviceStatus{
		Name:      serverName,
		IP:        targetIP,
		Port:      targetPort,
		IsOnline:  true,
		IsMounted: false,
		IsPaired:  true,
	}
	d.mu.Unlock()
	d.emitStatusChanged()
	warning := ""
	if tlsPort == 0 || certFP == "" {
		warning = "This server does not advertise TLS; pairing was performed over plaintext."
	}
	return true, serverName, warning, nil
}

func (d *DaemonService) Mount() (bool, string, *godbus.Error) {
	d.mu.RLock()
	targetIP := d.phoneIP
	targetPort := d.phonePort
	targetName := d.phoneName
	d.mu.RUnlock()

	return d.MountDevice(targetName, targetIP, targetPort)
}

func (d *DaemonService) MountDevice(name string, ip string, port int) (bool, string, *godbus.Error) {
	d.mu.RLock()
	targetIP := ip
	targetPort := port
	targetName := name

	// If IP is not provided, look up by name or fallback
	if targetIP == "" {
		for _, dev := range d.devices {
			if strings.EqualFold(dev.Name, targetName) {
				targetIP = dev.IP
				targetPort = dev.Port
				break
			}
		}
	}

	if targetIP == "" {
		targetIP = d.phoneIP
		targetPort = d.phonePort
		targetName = d.phoneName
	}
	d.mu.RUnlock()

	if targetIP == "" {
		return false, "Device not found on local network", nil
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}
	stored, _ := keyring.LookupDevice(targetName, targetIP)
	tlsPort, certFP := stored.TLSPort, stored.CertFingerprint

	deviceKey := keyring.NormalizeServerKey(targetName)
	token, err := keyring.GetToken(deviceKey)
	if err != nil || token == "" {
		return false, "Device not paired yet. Please pair first.", nil
	}

	if !client.VerifyTokenSecure(targetIP, targetPort, tlsPort, certFP, token) {
		if client.Ping(targetIP, targetPort) {
			d.mu.Lock()
			if dev, ok := d.devices[targetIP]; ok {
				dev.IsPaired = false
				d.devices[targetIP] = dev
			}
			d.mu.Unlock()
			d.emitStatusChanged()
			return false, "Device rejected token (app reinstalled or un-paired). Please pair again.", nil
		}
		return false, "Device is temporarily unreachable over Wi-Fi. Please check phone connection.", nil
	}

	if err := d.mounter.Mount(targetIP, targetPort, token); err != nil {
		if client.Ping(targetIP, targetPort) && !client.VerifyTokenSecure(targetIP, targetPort, tlsPort, certFP, token) {
			d.mu.Lock()
			if dev, ok := d.devices[targetIP]; ok {
				dev.IsPaired = false
				d.devices[targetIP] = dev
			}
			d.mu.Unlock()
			d.emitStatusChanged()
		}
		return false, err.Error(), nil
	}

	d.mu.Lock()
	delete(d.manualUnmounted, targetIP)
	if dev, ok := d.devices[targetIP]; ok {
		dev.IsMounted = true
		d.devices[targetIP] = dev
	}
	if targetIP == d.phoneIP {
		d.isMounted = true
	}
	d.mu.Unlock()

	d.emitStatusChanged()
	return true, "Mounted successfully", nil
}

func (d *DaemonService) Unmount() (bool, string, *godbus.Error) {
	d.mu.RLock()
	targetIP := d.phoneIP
	targetPort := d.phonePort
	d.mu.RUnlock()

	return d.UnmountDevice("", targetIP, targetPort)
}

func (d *DaemonService) UnmountDevice(name string, ip string, port int) (bool, string, *godbus.Error) {
	d.mu.RLock()
	targetIP := ip
	targetPort := port

	if targetIP == "" && name != "" {
		for _, dev := range d.devices {
			if strings.EqualFold(dev.Name, name) {
				targetIP = dev.IP
				targetPort = dev.Port
				break
			}
		}
	}

	if targetIP == "" {
		targetIP = d.phoneIP
		targetPort = d.phonePort
	}
	d.mu.RUnlock()

	if targetIP == "" {
		return false, "No device specified to unmount", nil
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}

	if err := d.mounter.Unmount(targetIP, targetPort); err != nil {
		return false, err.Error(), nil
	}

	// Mark as manually unmounted so auto-mount won't re-mount it during this session
	d.mu.Lock()
	d.manualUnmounted[targetIP] = true

	if dev, ok := d.devices[targetIP]; ok {
		dev.IsMounted = false
		d.devices[targetIP] = dev
	}
	if targetIP == d.phoneIP {
		d.isMounted = false
	}
	d.mu.Unlock()

	d.emitStatusChanged()
	return true, "Unmounted successfully", nil
}

func (d *DaemonService) OpenInNautilus() (bool, *godbus.Error) {
	d.mu.RLock()
	targetIP := d.phoneIP
	targetPort := d.phonePort
	d.mu.RUnlock()

	return d.OpenDeviceInFileManager("", targetIP, targetPort)
}

func (d *DaemonService) OpenDeviceInFileManager(name string, ip string, port int) (bool, *godbus.Error) {
	d.mu.RLock()
	targetIP := ip
	targetPort := port

	if targetIP == "" && name != "" {
		for _, dev := range d.devices {
			if strings.EqualFold(dev.Name, name) {
				targetIP = dev.IP
				targetPort = dev.Port
				break
			}
		}
	}

	if targetIP == "" {
		targetIP = d.phoneIP
		targetPort = d.phonePort
	}
	d.mu.RUnlock()

	if targetIP == "" {
		return false, godbus.NewError("org.apsu.Error.NoPhone", []interface{}{"No phone known"})
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}

	err := d.mounter.OpenInFileManager(targetIP, targetPort)
	if err != nil {
		return false, godbus.NewError("org.apsu.Error.OpenFailed", []interface{}{err.Error()})
	}
	return true, nil
}

type SyncFolderMappingDTO struct {
	Name      string `json:"name"`
	LocalPath string `json:"localPath"`
}

func (d *DaemonService) GetSyncFolders(deviceName, ip string, port int) (string, *godbus.Error) {
	d.mu.RLock()
	targetIP := ip
	targetPort := port
	targetName := deviceName
	if targetIP == "" && targetName != "" {
		for _, dev := range d.devices {
			if strings.EqualFold(dev.Name, targetName) {
				targetIP = dev.IP
				targetPort = dev.Port
				break
			}
		}
	}
	if targetIP == "" {
		targetIP = d.phoneIP
		targetPort = d.phonePort
		targetName = d.phoneName
	}
	d.mu.RUnlock()

	if targetIP == "" {
		return "[]", nil
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}

	stored, _ := keyring.LookupDevice(targetName, targetIP)
	info, err := client.FetchServerInfoSecure(targetIP, targetPort, stored.TLSPort, stored.CertFingerprint)
	if err != nil || info == nil {
		return "[]", nil
	}

	mappings := keyring.GetSyncMappings(targetName)
	var list []SyncFolderMappingDTO
	var syncNames []string
	for _, f := range info.Folders {
		if f.IsSync {
			syncNames = append(syncNames, f.Name)
			list = append(list, SyncFolderMappingDTO{
				Name:      f.Name,
				LocalPath: mappings[f.Name],
			})
		}
	}

	_ = keyring.EnsureSyncFoldersInConfig(targetName, syncNames)

	bytes, err := json.Marshal(list)
	if err != nil {
		return "[]", nil
	}
	return string(bytes), nil
}

func (d *DaemonService) GetSyncHistory(limit int) (string, *godbus.Error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > apsusync.MaxSyncSessions {
		limit = apsusync.MaxSyncSessions
	}
	logPath, err := apsusync.GetLogPath()
	if err != nil {
		return "", godbus.NewError("org.apsu.Error.HistoryPath", []interface{}{err.Error()})
	}
	sessions, err := apsusync.ReadHistory(logPath, limit)
	if err != nil {
		return "", godbus.NewError("org.apsu.Error.HistoryRead", []interface{}{err.Error()})
	}
	data, err := json.Marshal(sessions)
	if err != nil {
		return "", godbus.NewError("org.apsu.Error.Marshal", []interface{}{err.Error()})
	}
	return string(data), nil
}

func (d *DaemonService) GetProtectedSyncPaths() (string, *godbus.Error) {
	policy := apsusync.GetProtectedSyncPathPolicy()
	data, err := json.Marshal(policy)
	if err != nil {
		return "", godbus.NewError("org.apsu.Error.ProtectedPaths", []interface{}{err.Error()})
	}
	return string(data), nil
}

func (d *DaemonService) ClearSyncHistory() (bool, *godbus.Error) {
	logPath, err := apsusync.GetLogPath()
	if err != nil {
		return false, godbus.NewError("org.apsu.Error.HistoryPath", []interface{}{err.Error()})
	}
	if err := apsusync.ClearHistory(logPath); err != nil {
		return false, godbus.NewError("org.apsu.Error.ClearFailed", []interface{}{err.Error()})
	}
	return true, nil
}

func (d *DaemonService) SetSyncFolderMapping(deviceName, remoteFolder, localPath string) (bool, *godbus.Error) {
	if deviceName == "" || remoteFolder == "" {
		return false, godbus.NewError("org.apsu.Error.InvalidArgs", []interface{}{"Device name and remote folder are required"})
	}
	err := keyring.SetSyncMapping(deviceName, remoteFolder, localPath)
	if err != nil {
		return false, godbus.NewError("org.apsu.Error.SaveFailed", []interface{}{err.Error()})
	}
	return true, nil
}

func (d *DaemonService) SetSyncFolderMappings(deviceName, jsonMappings string) (bool, *godbus.Error) {
	if deviceName == "" || jsonMappings == "" {
		return false, godbus.NewError("org.apsu.Error.InvalidArgs", []interface{}{"Device name and jsonMappings are required"})
	}
	var mappings map[string]string
	if err := json.Unmarshal([]byte(jsonMappings), &mappings); err != nil {
		return false, godbus.NewError("org.apsu.Error.InvalidJSON", []interface{}{err.Error()})
	}
	if err := keyring.SetSyncMappingsBatch(deviceName, mappings); err != nil {
		return false, godbus.NewError("org.apsu.Error.SaveFailed", []interface{}{err.Error()})
	}
	return true, nil
}

func (d *DaemonService) SyncDevice(deviceName, ip string, port int, allowMassDeletion bool) (bool, string, string, *godbus.Error) {
	d.mu.Lock()
	targetIP := ip
	targetPort := port
	targetName := deviceName
	if targetIP == "" && targetName != "" {
		for _, dev := range d.devices {
			if strings.EqualFold(dev.Name, targetName) {
				targetIP = dev.IP
				targetPort = dev.Port
				break
			}
		}
	}
	if targetIP == "" {
		targetIP = d.phoneIP
		targetPort = d.phonePort
		targetName = d.phoneName
	}

	if targetIP == "" {
		d.mu.Unlock()
		return false, "", "No device found to sync", nil
	}
	if targetPort <= 0 {
		targetPort = client.DefaultPort
	}

	// Prevent duplicate concurrent sync runs for the same device
	if d.syncingDevices[targetName] {
		d.mu.Unlock()
		return false, "", "Sync already in progress for this device", nil
	}

	d.syncingDevices[targetName] = true
	if dev, ok := d.devices[targetIP]; ok {
		dev.IsSyncing = true
		d.devices[targetIP] = dev
	}
	d.mu.Unlock()

	deviceKey := keyring.NormalizeServerKey(targetName)
	token, err := keyring.GetToken(deviceKey)
	if err != nil || token == "" {
		d.mu.Lock()
		delete(d.syncingDevices, targetName)
		if dev, ok := d.devices[targetIP]; ok {
			dev.IsSyncing = false
			d.devices[targetIP] = dev
		}
		d.mu.Unlock()
		return false, "", "Device is not paired yet. Please pair first.", nil
	}

	d.emitSyncStarted(targetName)
	d.emitStatusChanged()

	// Run sync in background goroutine to avoid blocking D-Bus calls or timing out
	go func() {
		defer func() {
			d.mu.Lock()
			delete(d.syncingDevices, targetName)
			if dev, ok := d.devices[targetIP]; ok {
				dev.IsSyncing = false
				d.devices[targetIP] = dev
			}
			d.mu.Unlock()
			d.emitStatusChanged()
		}()

		logger, loggerErr := apsusync.NewSyncLogger("")
		if loggerErr != nil {
			d.emitSyncCompleted(targetName, false, loggerErr.Error())
			return
		}
		engine := apsusync.NewSyncEngineWithProgress(logger)
		engine.AllowMassDeletion = allowMassDeletion
		stats, summary, err := engine.SyncDevice(targetName, targetIP, targetPort, token)
		if err != nil {
			d.emitSyncCompleted(targetName, false, err.Error())
			return
		}

		success := stats.ErrorCount == 0
		d.emitSyncCompleted(targetName, success, summary)
	}()

	return true, "Sync started", "", nil
}

func (d *DaemonService) emitSyncStarted(deviceName string) {
	if d.conn != nil {
		_ = d.conn.Emit(ObjectPath, InterfaceName+".SyncStarted", deviceName)
	}
}

func (d *DaemonService) emitSyncCompleted(deviceName string, success bool, message string) {
	if d.conn != nil {
		_ = d.conn.Emit(ObjectPath, InterfaceName+".SyncCompleted", deviceName, success, message)
	}
}

func (d *DaemonService) emitStatusChanged() {
	if d.conn != nil {
		_ = d.conn.Emit(ObjectPath, InterfaceName+".StatusChanged", d.phoneFound, d.isMounted)
	}
}

func (d *DaemonService) StartMonitor() {
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		var lastSubnetScan time.Time

		for {
			select {
			case <-d.stopChan:
				return
			case <-ticker.C:
				includeSubnets := time.Since(lastSubnetScan) >= 30*time.Second
				if includeSubnets {
					lastSubnetScan = time.Now()
				}
				d.checkStatus(includeSubnets)
			}
		}
	}()
}

func (d *DaemonService) checkStatus(includeSubnets bool) {
	cfg, cfgErr := keyring.LoadConfig()
	if cfgErr != nil && !os.IsNotExist(cfgErr) {
		fmt.Printf("Failed to load client config: %v\n", cfgErr)
		return
	}

	// Discover devices via mDNS
	var discovered []discovery.DiscoveredDevice
	var err error
	if includeSubnets {
		discovered, err = discoveryScan(1500 * time.Millisecond)
	} else {
		discovered, err = discoveryScanMDNS(1500 * time.Millisecond)
	}
	if err != nil {
		discovered = nil
	}

	newDevices := make(map[string]DeviceStatus)

	// Add discovered devices
	for _, disc := range discovered {
		isMounted, mountErr := d.mounter.IsMounted(disc.IP, disc.Port)
		if mountErr != nil {
			fmt.Printf("Failed to inspect mount state for %s: %v\n", disc.IP, mountErr)
		}
		discoveredTLS, _ := keyring.LookupDevice(disc.Name, disc.IP)
		name := disc.Name
		if actualName := client.FetchServerNameSecure(disc.IP, disc.Port, discoveredTLS.TLSPort, discoveredTLS.CertFingerprint); actualName != "" {
			name = actualName
		}

		// Look up token strictly for known paired devices (do not leak DefaultToken to unknown devices)
		token := ""
		if p, ok := cfg.PairedDevices[name]; ok && p.Token != "" {
			token = p.Token
		} else if p, ok := cfg.PairedDevices[disc.Name]; ok && p.Token != "" {
			token = p.Token
		} else {
			for _, p := range cfg.PairedDevices {
				if p.IP == disc.IP && p.Token != "" {
					token = p.Token
					break
				}
			}
		}
		if token == "" {
			deviceKey := keyring.NormalizeServerKey(name)
			if t, err := keyring.GetToken(deviceKey); err == nil && t != "" {
				token = t
			} else if disc.Name != name {
				if t, err := keyring.GetToken(keyring.NormalizeServerKey(disc.Name)); err == nil && t != "" {
					token = t
				}
			}
		}
		tlsPort, certFP := 0, ""
		if stored, ok := keyring.LookupDevice(name, disc.IP); ok {
			tlsPort = stored.TLSPort
			certFP = stored.CertFingerprint
		}

		isPaired := false
		if token != "" {
			if d.verifyAndTouch(disc.IP, disc.Port, tlsPort, certFP, token) {
				isPaired = true
				// Requirement 2: Token matched! Sync device name in config if changed
				if existing, ok := cfg.PairedDevices[name]; !ok ||
					existing.IP != disc.IP || existing.Port != disc.Port ||
					existing.TLSPort != tlsPort || existing.CertFingerprint != certFP {
					if updateErr := keyring.UpdatePairedDeviceSecure(name, disc.IP, disc.Port, tlsPort, certFP, token); updateErr != nil {
						fmt.Printf("Failed to update device %s: %v\n", name, updateErr)
					}
				}
			}
		}
		if isMounted {
			isPaired = true
		}

		var hasSyncFolders bool
		var syncFolderNames []string
		if isPaired {
			if info, err := client.FetchServerInfoSecure(disc.IP, disc.Port, tlsPort, certFP); err == nil && info != nil {
				for _, f := range info.Folders {
					if f.IsSync {
						hasSyncFolders = true
						syncFolderNames = append(syncFolderNames, f.Name)
					}
				}
				if hasSyncFolders {
					_ = keyring.EnsureSyncFoldersInConfig(name, syncFolderNames)
				}
			}
		}

		d.mu.RLock()
		isSyncing := d.syncingDevices[name]
		d.mu.RUnlock()

		newDevices[disc.IP] = DeviceStatus{
			Name:           name,
			IP:             disc.IP,
			Port:           disc.Port,
			IsOnline:       true,
			IsMounted:      isMounted,
			IsPaired:       isPaired,
			HasSyncFolders: hasSyncFolders,
			SyncFolders:    syncFolderNames,
			IsSyncing:      isSyncing,
		}
	}

	// Add known paired devices from config if not yet in newDevices
	probedThisTick := make(map[string]bool)
	for _, p := range cfg.PairedDevices {
		if _, exists := newDevices[p.IP]; !exists {
			now := time.Now()
			d.mu.RLock()
			next, hasNext := d.nextProbe[p.IP]
			d.mu.RUnlock()
			online := false
			if !hasNext || !now.Before(next) {
				probedThisTick[p.IP] = true
				online = client.Ping(p.IP, p.Port)
			}
			isMounted, mountErr := d.mounter.IsMounted(p.IP, p.Port)
			if mountErr != nil {
				fmt.Printf("Failed to inspect mount state for %s: %v\n", p.IP, mountErr)
			}
			name := p.Name
			if online {
				if actualName := client.FetchServerNameSecure(p.IP, p.Port, p.TLSPort, p.CertFingerprint); actualName != "" {
					name = actualName
				}
			}

			token := p.Token
			if token == "" {
				deviceKey := keyring.NormalizeServerKey(name)
				token, _ = keyring.GetToken(deviceKey)
			}

			tlsPort := p.TLSPort
			certFP := p.CertFingerprint

			isPaired := token != ""
			if online && token != "" {
				if d.verifyAndTouch(p.IP, p.Port, tlsPort, certFP, token) {
					// Requirement 2: Token matched! Sync device name in config if changed
					if name != p.Name {
						if updateErr := keyring.UpdatePairedDeviceSecure(name, p.IP, p.Port, tlsPort, certFP, token); updateErr != nil {
							fmt.Printf("Failed to update device %s: %v\n", name, updateErr)
						}
					}
				} else {
					isPaired = false
				}
			}
			if isMounted {
				isPaired = true
			}

			var hasSyncFolders bool
			var syncFolderNames []string
			if isPaired && online {
				if info, err := client.FetchServerInfoSecure(p.IP, p.Port, tlsPort, certFP); err == nil && info != nil {
					for _, f := range info.Folders {
						if f.IsSync {
							hasSyncFolders = true
							syncFolderNames = append(syncFolderNames, f.Name)
						}
					}
					if hasSyncFolders {
						_ = keyring.EnsureSyncFoldersInConfig(name, syncFolderNames)
					}
				}
			}

			d.mu.RLock()
			isSyncing := d.syncingDevices[name]
			d.mu.RUnlock()

			newDevices[p.IP] = DeviceStatus{
				Name:           name,
				IP:             p.IP,
				Port:           p.Port,
				IsOnline:       online,
				IsMounted:      isMounted,
				IsPaired:       isPaired,
				HasSyncFolders: hasSyncFolders,
				SyncFolders:    syncFolderNames,
				IsSyncing:      isSyncing,
			}
		}
	}

	// Refresh connection metadata under lock, then perform network/subprocess
	// operations outside the lock so status polling stays responsive.
	type mountCandidate struct {
		ip  string
		dev DeviceStatus
	}
	var autoMount []mountCandidate
	var offlineUnmount []DeviceStatus
	d.mu.Lock()
	now := time.Now()
	if d.lastSeen == nil {
		d.lastSeen = make(map[string]time.Time)
	}
	for ip, dev := range newDevices {
		if dev.IsOnline {
			d.offlineFailures[ip] = 0
			delete(d.nextProbe, ip)
			d.lastSeen[ip] = now
		}
		last := d.lastSeen[ip]
		if !last.IsZero() {
			dev.LastSeen = last.UTC().Format(time.RFC3339)
		}
		dev.ConnectionState = connectionState(dev.IsOnline, dev.IsPaired, last)
		newDevices[ip] = dev
	}
	for ip, dev := range newDevices {
		if dev.IsOnline {
			if dev.IsMounted {
				delete(d.manualUnmounted, ip)
			} else if dev.IsPaired && !d.manualUnmounted[ip] {
				autoMount = append(autoMount, mountCandidate{ip: ip, dev: dev})
			}
		} else {
			delete(d.manualUnmounted, ip)
			if probedThisTick[ip] {
				d.offlineFailures[ip]++
				d.nextProbe[ip] = now.Add(probeBackoff(d.offlineFailures[ip]))
			}
			if dev.IsMounted {
				if d.offlineFailures[ip] >= 3 {
					offlineUnmount = append(offlineUnmount, dev)
				}
			}
		}
	}
	d.mu.Unlock()

	for _, candidate := range autoMount {
		deviceKey := keyring.NormalizeServerKey(candidate.dev.Name)
		token, _ := keyring.GetToken(deviceKey)
		if token == "" {
			continue
		}
		if err := d.mounter.Mount(candidate.dev.IP, candidate.dev.Port, token); err == nil {
			candidate.dev.IsMounted = true
			newDevices[candidate.ip] = candidate.dev
			d.mu.Lock()
			delete(d.manualUnmounted, candidate.ip)
			d.mu.Unlock()
		}
	}
	for _, dev := range offlineUnmount {
		if !client.Ping(dev.IP, dev.Port) {
			_ = d.mounter.Unmount(dev.IP, dev.Port)
			dev.IsMounted = false
			newDevices[dev.IP] = dev
		}
		d.mu.Lock()
		d.offlineFailures[dev.IP] = 0
		delete(d.nextProbe, dev.IP)
		d.mu.Unlock()
	}

	// Determine primary phone for backwards compatibility
	var primaryFound bool
	var primaryName, primaryIP string
	var primaryPort int
	var primaryMounted bool

	for _, dev := range newDevices {
		if dev.IsOnline {
			primaryFound = true
			primaryName = dev.Name
			primaryIP = dev.IP
			primaryPort = dev.Port
			primaryMounted = dev.IsMounted
			if dev.IsMounted {
				break
			}
		}
	}

	d.mu.Lock()
	d.devices = newDevices
	changed := (d.phoneFound != primaryFound) || (d.isMounted != primaryMounted) || (d.phoneIP != primaryIP)
	d.phoneFound = primaryFound
	if primaryName != "" {
		d.phoneName = primaryName
	}
	if primaryIP != "" {
		d.phoneIP = primaryIP
		d.phonePort = primaryPort
	}
	d.isMounted = primaryMounted
	d.mu.Unlock()

	if changed {
		d.emitStatusChanged()
	}
}

func connectionState(online, paired bool, lastSeen time.Time) string {
	if online {
		if paired {
			return "connected"
		}
		return "pairing_required"
	}
	if !lastSeen.IsZero() {
		return "disconnected"
	}
	return "unknown"
}

func probeBackoff(failures int) time.Duration {
	if failures <= 0 {
		return 0
	}
	delay := 3 * time.Second
	for i := 1; i < failures && delay < time.Minute; i++ {
		delay *= 2
	}
	if delay > time.Minute {
		delay = time.Minute
	}
	return delay
}

func (d *DaemonService) markLastSeen(ip string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lastSeen == nil {
		d.lastSeen = make(map[string]time.Time)
	}
	d.lastSeen[ip] = time.Now()
}

func (d *DaemonService) verifyAndTouch(ip string, port, tlsPort int, certFP, token string) bool {
	if _, err := client.SendHeartbeatSecure(ip, port, tlsPort, certFP, token); err == nil {
		d.markLastSeen(ip)
		return true
	}
	if client.VerifyTokenSecure(ip, port, tlsPort, certFP, token) {
		d.markLastSeen(ip)
		return true
	}
	return false
}

func (d *DaemonService) Stop() {
	close(d.stopChan)

	// Unmount all currently mounted devices on daemon shutdown
	d.mu.RLock()
	var mountedIPs []struct {
		ip   string
		port int
	}
	for _, dev := range d.devices {
		if dev.IsMounted {
			port := dev.Port
			if port <= 0 {
				port = client.DefaultPort
			}
			mountedIPs = append(mountedIPs, struct {
				ip   string
				port int
			}{ip: dev.IP, port: port})
		}
	}
	d.mu.RUnlock()

	for _, m := range mountedIPs {
		_ = d.mounter.Unmount(m.ip, m.port)
	}
}
