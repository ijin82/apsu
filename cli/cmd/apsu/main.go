package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	godbus "github.com/godbus/dbus/v5"
	"github.com/spf13/cobra"

	"apsu/cli/internal/client"
	"apsu/cli/internal/dbus"
	"apsu/cli/internal/discovery"
	"apsu/cli/internal/keyring"
	"apsu/cli/internal/mount"
	apsusync "apsu/cli/internal/sync"
)

var rootCmd = &cobra.Command{
	Use:           "apsu",
	Short:         "Apsu - Android Phone Sync Utility for Linux GNOME",
	SilenceUsage:  true,
	SilenceErrors: true,
}

var errCommandFailed = errors.New("command failed")
var scanDevices = discovery.Scan
var getMounter = mount.GetMounter
var unmountViaDaemon = tryUnmountViaDaemon
var scanTimeout = 3 * time.Second

func failCommand(format string, args ...interface{}) error {
	fmt.Printf(format, args...)
	return errCommandFailed
}

func loadClientConfig() (keyring.Config, error) {
	cfg, err := keyring.LoadConfig()
	if err == nil || os.IsNotExist(err) {
		return cfg, nil
	}
	path, pathErr := keyring.ConfigPath()
	if pathErr != nil || path == "" {
		path = "~/.config/apsu/client_config.json"
	}
	return cfg, fmt.Errorf("failed to load client config %s: %w; run 'apsu pair' or repair the file", path, err)
}

// tryUnmountViaDaemon asks the running user daemon to unmount the device. The
// daemon records the manual unmount so its auto-mount loop does not immediately
// mount the device again. handled is false when the daemon is unavailable.
func tryUnmountViaDaemon(name, ip string, port int) (handled, success bool, message string) {
	conn, err := godbus.SessionBus()
	if err != nil {
		return false, false, ""
	}
	call := conn.Object(dbus.InterfaceName, dbus.ObjectPath).Call(
		dbus.InterfaceName+".UnmountDevice",
		0,
		name,
		ip,
		port,
	)
	if call.Err != nil {
		return false, false, ""
	}
	if err := call.Store(&success, &message); err != nil {
		return false, false, ""
	}
	return true, success, message
}

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Scan local network for active Apsu phones",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Printf("🔍 Scanning local network for Apsu devices (%s)...\n", scanTimeout)
		devices, err := scanDevices(scanTimeout)
		if err != nil {
			return failCommand("❌ Scan error: %v\n", err)
		}
		if len(devices) == 0 {
			fmt.Println("No Apsu devices found. Make sure Apsu server is started on the phone and connected to the same Wi-Fi.")
			return nil
		}

		fmt.Printf("✅ Found %d device(s):\n\n", len(devices))
		for i, d := range devices {
			fmt.Printf(" [%d] %s\n", i+1, d.Name)
			fmt.Printf("     IP:   %s:%d\n", d.IP, d.Port)
			fmt.Printf("     Host: %s\n\n", d.Host)
		}
		return nil
	},
}

var (
	pairIP   string
	pairPort int
	pairPIN  string
)

var pairCmd = &cobra.Command{
	Use:   "pair",
	Short: "Pair this computer with your phone using a 6-digit PIN",
	RunE: func(cmd *cobra.Command, args []string) error {
		targetIP := pairIP
		targetPort := pairPort

		if targetIP == "" {
			fmt.Println("🔍 Searching for phone on Wi-Fi...")
			devices, _ := scanDevices(2 * time.Second)
			if len(devices) > 0 {
				targetIP = devices[0].IP
				targetPort = devices[0].Port
				fmt.Printf("✅ Found phone '%s' at %s:%d\n", devices[0].Name, targetIP, targetPort)
			} else {
				fmt.Print("Phone not auto-detected. Enter IP address shown on phone (e.g. 192.168.3.40): ")
				reader := bufio.NewReader(os.Stdin)
				input, _ := reader.ReadString('\n')
				targetIP = strings.TrimSpace(input)
				if targetIP == "" {
					fmt.Println("Cancelled.")
					return nil
				}
				if targetPort == 0 {
					targetPort = client.DefaultPort
				}
			}
		}

		pin := pairPIN
		if pin != "" {
			fmt.Println("⚠️ Passing --pin exposes the PIN in shell history and process arguments; prefer APSU_PIN or the interactive prompt.")
		}
		if pin == "" {
			pin = strings.TrimSpace(os.Getenv("APSU_PIN"))
		}
		if pin == "" {
			fmt.Print("Enter the 6-digit PIN shown on phone: ")
			reader := bufio.NewReader(os.Stdin)
			input, _ := reader.ReadString('\n')
			pin = strings.TrimSpace(input)
		}

		if len(pin) != 6 {
			return failCommand("❌ Invalid PIN: must be exactly 6 digits.\n")
		}

		fmt.Println("🤝 Pairing...")
		token, serverName, tlsPort, certFP, err := client.PairSecure(targetIP, targetPort, pin, "")
		if err != nil {
			return failCommand("❌ Pairing failed: %v\n", err)
		}

		if err := keyring.UpdatePairedDeviceSecure(serverName, targetIP, targetPort, tlsPort, certFP, token); err != nil {
			return failCommand("❌ Failed to save pairing: %v\n", err)
		}
		if tlsPort == 0 || certFP == "" {
			fmt.Println("⚠️ This server does not advertise TLS; pairing data was sent over plaintext.")
		}

		fmt.Printf("🎉 Successfully paired with '%s'!\n", serverName)
		fmt.Println("Token saved in configuration.")
		fmt.Println("You can now run 'apsu mount' to access the phone.")
		return nil
	},
}

var openAfterMount bool

var mountCmd = &cobra.Command{
	Use:   "mount [device_name]",
	Short: "Mount phone drive in file manager (Nautilus)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadClientConfig()
		if err != nil {
			return failCommand("❌ %v\n", err)
		}

		targetName := ""
		if len(args) > 0 {
			targetName = args[0]
		}

		targetIP, targetPort := "", 0
		if dev, ok := keyring.ResolveDevice(cfg, targetName); ok {
			targetName = dev.Name
			targetIP = dev.IP
			targetPort = dev.Port
		}

		// Verify or discover IP if missing or unreachable
		if targetIP == "" || !client.Ping(targetIP, targetPort) {
			fmt.Println("🔍 Searching for devices on network...")
			devices, err := scanDevices(2 * time.Second)
			if err == nil && len(devices) > 0 {
				var matched *discovery.DiscoveredDevice
				if targetName != "" {
					for _, d := range devices {
						if strings.EqualFold(d.Name, targetName) {
							matched = &d
							break
						}
					}
				} else {
					matched = &devices[0]
				}

				if matched != nil {
					targetIP = matched.IP
					targetPort = matched.Port
					targetName = matched.Name
					cfg.LastServerName = targetName
					cfg.LastServerIP = targetIP
					cfg.LastServerPort = targetPort
					if err := keyring.SaveConfig(cfg); err != nil {
						fmt.Printf("⚠️ Failed to save the selected device: %v\n", err)
					}
				}
			}
		}

		if targetIP == "" {
			return failCommand("❌ Phone not found on local Wi-Fi. Ensure Apsu server is running.\n")
		}

		deviceKey := keyring.NormalizeServerKey(targetName)
		token, err := keyring.GetToken(deviceKey)
		if err != nil || token == "" {
			return failCommand("❌ Device not paired yet. Please run 'apsu pair' first.\n")
		}

		stored, _ := keyring.LookupDevice(targetName, targetIP)
		if !client.VerifyTokenSecure(targetIP, targetPort, stored.TLSPort, stored.CertFingerprint, token) {
			fmt.Println("❌ Device rejected the saved token (pairing mismatch or app reinstalled on phone).")
			fmt.Println("👉 Please run 'apsu pair' to pair with the phone again.")
			return errCommandFailed
		}

		if err := keyring.UpdatePairedDeviceSecure(targetName, targetIP, targetPort, stored.TLSPort, stored.CertFingerprint, token); err != nil {
			fmt.Printf("⚠️ Failed to update the paired device: %v\n", err)
		}

		m := getMounter()
		isMounted, mountErr := m.IsMounted(targetIP, targetPort)
		if mountErr != nil {
			fmt.Printf("⚠️ Could not inspect mount state: %v\n", mountErr)
		}
		if isMounted {
			fmt.Printf("Phone '%s' is already mounted at %s:%d\n", targetName, targetIP, targetPort)
		} else {
			fmt.Printf("📁 Mounting %s (%s:%d)...\n", targetName, targetIP, targetPort)
			if err := m.Mount(targetIP, targetPort, token); err != nil {
				return failCommand("❌ Mount error: %v\n", err)
			}
			fmt.Println("✅ Successfully mounted! Accessible in Nautilus.")
		}

		if openAfterMount {
			_ = m.OpenInFileManager(targetIP, targetPort)
		}
		return nil
	},
}

var unmountCmd = &cobra.Command{
	Use:   "unmount [device_name]",
	Short: "Unmount phone drive",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadClientConfig()
		if err != nil {
			return failCommand("❌ %v\n", err)
		}
		m := getMounter()

		requestedName := ""
		if len(args) > 0 {
			requestedName = args[0]
		}
		dev, _ := keyring.ResolveDevice(cfg, requestedName)
		targetIP := dev.IP
		targetPort := dev.Port

		if targetIP == "" {
			return failCommand("❌ No known phone recorded. Run 'apsu mount' first.\n")
		}

		fmt.Printf("Unmounting %s:%d...\n", targetIP, targetPort)
		if handled, success, message := unmountViaDaemon(requestedName, targetIP, targetPort); handled {
			if !success {
				if message == "" {
					message = "unknown error"
				}
				return failCommand("❌ Unmount error: %s\n", message)
			}
			fmt.Println("✅ Unmounted successfully.")
			return nil
		}
		if err := m.Unmount(targetIP, targetPort); err != nil {
			return failCommand("❌ Unmount error: %v\n", err)
		}
		fmt.Println("✅ Unmounted successfully.")
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check connection and mount status of all devices",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadClientConfig()
		if err != nil {
			return failCommand("❌ %v\n", err)
		}
		m := getMounter()

		fmt.Println("Apsu Multi-Device Status:")

		if len(cfg.PairedDevices) == 0 && cfg.LastServerName == "" {
			fmt.Println("  No paired devices. Run 'apsu pair' to add a device.")
			return nil
		}

		// Ensure primary device is represented
		devicesToShow := make(map[string]keyring.DeviceInfo)
		for k, v := range cfg.PairedDevices {
			devicesToShow[k] = v
		}
		if cfg.LastServerName != "" {
			if _, exists := devicesToShow[cfg.LastServerName]; !exists {
				devicesToShow[cfg.LastServerName] = keyring.DeviceInfo{
					Name: cfg.LastServerName,
					IP:   cfg.LastServerIP,
					Port: cfg.LastServerPort,
				}
			}
		}

		for name, dev := range devicesToShow {
			deviceKey := keyring.NormalizeServerKey(name)
			token, _ := keyring.GetToken(deviceKey)

			isReachable := false
			if dev.IP != "" {
				isReachable = client.Ping(dev.IP, dev.Port)
				if isReachable {
					if actualName := client.FetchServerNameSecure(dev.IP, dev.Port, dev.TLSPort, dev.CertFingerprint); actualName != "" && actualName != name {
						name = actualName
					}
				}
			}

			isMounted := false
			if dev.IP != "" {
				var mountErr error
				isMounted, mountErr = m.IsMounted(dev.IP, dev.Port)
				if mountErr != nil {
					fmt.Printf("   Mount:    ⚠️ Could not inspect mount state: %v\n", mountErr)
				}
			}

			fmt.Printf("\n📱 Device: %s (%s:%d)\n", name, dev.IP, dev.Port)
			if token != "" && isReachable {
				if client.VerifyTokenSecure(dev.IP, dev.Port, dev.TLSPort, dev.CertFingerprint, token) {
					fmt.Println("   Pairing:  ✅ Paired")
					if err := keyring.UpdatePairedDeviceSecure(name, dev.IP, dev.Port, dev.TLSPort, dev.CertFingerprint, token); err != nil {
						fmt.Printf("   ⚠️ Failed to update the paired device: %v\n", err)
					}
				} else {
					fmt.Println("   Pairing:  ⚠️ Invalid/Expired Token (re-pair required: 'apsu pair')")
				}
			} else if token != "" {
				fmt.Println("   Pairing:  ⚪ Paired (offline)")
			} else {
				fmt.Println("   Pairing:  ❌ Token not found (run 'apsu pair')")
			}

			if isReachable {
				fmt.Println("   Network:  🟢 Online")
			} else {
				fmt.Println("   Network:  🔴 Offline")
			}

			if isMounted {
				fmt.Println("   Mount:    📂 Mounted in GVFS / Nautilus")
			} else {
				fmt.Println("   Mount:    ⚪ Unmounted")
			}
		}
		return nil
	},
}

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run background D-Bus service for GNOME Shell extension",
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := connectDaemonBus()
		if err != nil {
			return failCommand("Failed to connect to session bus: %v\n", err)
		}
		defer conn.Close()

		reply, err := conn.RequestName("org.apsu.Daemon", godbus.NameFlagDoNotQueue)
		if err != nil {
			return failCommand("Failed to request D-Bus name: %v\n", err)
		}
		if reply != godbus.RequestNameReplyPrimaryOwner {
			return failCommand("Another instance of apsu daemon is already running.\n")
		}

		service := dbus.NewDaemonService(conn)
		if err := conn.Export(service, dbus.ObjectPath, dbus.InterfaceName); err != nil {
			return failCommand("Failed to export D-Bus service: %v\n", err)
		}

		service.StartMonitor()
		fmt.Println("🚀 Apsu D-Bus daemon running on org.apsu.Daemon...")

		waitForDaemonSignal()

		fmt.Println("\nStopping daemon...")
		service.Stop()
		return nil
	},
}

var connectDaemonBus = func() (dbus.DBusConn, error) {
	return godbus.ConnectSessionBus()
}

var waitForDaemonSignal = func() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan
}

var (
	syncList              bool
	syncMap               string
	syncAllowMassDeletion bool
)

var syncCmd = &cobra.Command{
	Use:   "sync [device_name]",
	Short: "Synchronize desktop folders to phone (Desktop ➔ Phone One-Way Sync)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadClientConfig()
		if err != nil {
			return failCommand("❌ %v\n", err)
		}
		targetName := cfg.LastServerName
		if len(args) > 0 {
			targetName = args[0]
		}
		if targetName == "" {
			for name := range cfg.PairedDevices {
				targetName = name
				break
			}
		}

		if targetName == "" {
			return failCommand("❌ No device specified and no paired devices found. Run 'apsu pair' first.\n")
		}

		// Handle --map flag: e.g. --map "Music=/home/user/Music"
		if syncMap != "" {
			parts := strings.SplitN(syncMap, "=", 2)
			if len(parts) != 2 {
				return failCommand("❌ Invalid --map format. Use: --map \"RemoteFolder=/path/to/local\"\n")
			}
			remoteFolder := strings.TrimSpace(parts[0])
			localPath := strings.TrimSpace(parts[1])
			absPath, err := filepath.Abs(localPath)
			if err == nil {
				localPath = absPath
			}
			if err := keyring.SetSyncMapping(targetName, remoteFolder, localPath); err != nil {
				return failCommand("❌ Failed to save mapping: %v\n", err)
			}
			fmt.Printf("✅ Mapped remote folder '%s' to '%s' for device '%s'\n", remoteFolder, localPath, targetName)
			return nil
		}

		// Handle --list flag
		if syncList {
			mappings := keyring.GetSyncMappings(targetName)
			configPath, pathErr := keyring.ConfigPath()
			if pathErr != nil || configPath == "" {
				configPath = "~/.config/apsu/client_config.json"
			}
			fmt.Printf("Sync Folder Mappings for '%s':\n", targetName)
			if len(mappings) == 0 {
				fmt.Println("  (No mappings configured yet. Run 'apsu sync' while device is online to discover folders)")
				return nil
			}
			for rFolder, lPath := range mappings {
				status := "configured"
				if lPath == "" {
					status = fmt.Sprintf("unmapped (edit in %s)", configPath)
				} else if _, err := os.Stat(lPath); err != nil {
					status = "local path not found"
				}
				fmt.Printf("  • %s -> %s [%s]\n", rFolder, lPath, status)
			}
			return nil
		}

		// Find device IP and port
		targetIP, targetPort := "", 0
		if dev, ok := keyring.ResolveDevice(cfg, targetName); ok {
			targetName = dev.Name
			targetIP = dev.IP
			targetPort = dev.Port
		}

		if targetIP == "" {
			devices, _ := scanDevices(2 * time.Second)
			for _, dev := range devices {
				if strings.EqualFold(dev.Name, targetName) {
					targetIP = dev.IP
					targetPort = dev.Port
					break
				}
			}
		}

		if targetIP == "" {
			return failCommand("❌ Device '%s' not found on local network.\n", targetName)
		}
		if targetPort <= 0 {
			targetPort = client.DefaultPort
		}

		deviceKey := keyring.NormalizeServerKey(targetName)
		token, err := keyring.GetToken(deviceKey)
		if token == "" {
			return failCommand("❌ Device '%s' not paired yet. Please run 'apsu pair' first.\n", targetName)
		}

		stored, _ := keyring.LookupDevice(targetName, targetIP)
		if !client.VerifyTokenSecure(targetIP, targetPort, stored.TLSPort, stored.CertFingerprint, token) {
			return failCommand("❌ Device rejected saved token. Please run 'apsu pair' again.\n")
		}

		logger, err := apsusync.NewSyncLogger("")
		if err != nil {
			return failCommand("❌ Failed to initialize sync logger: %v\n", err)
		}
		engine := apsusync.NewSyncEngineWithProgress(logger)
		engine.AllowMassDeletion = syncAllowMassDeletion
		historyPath, pathErr := apsusync.GetLogPath()
		if pathErr != nil {
			historyPath = "~/.config/apsu/sync_history.log"
		}

		fmt.Printf("🔄 Synchronizing folders for '%s' (%s:%d)...\n", targetName, targetIP, targetPort)
		stats, summary, err := engine.SyncDevice(targetName, targetIP, targetPort, token)
		if err != nil {
			return failCommand("❌ Sync failed: %v\n", err)
		}

		if stats.ErrorCount > 0 {
			fmt.Printf("⚠️ Sync incomplete: %s\n", summary)
			fmt.Printf("⚠️ %d errors encountered. Check %s for details.\n", stats.ErrorCount, historyPath)
			return errCommandFailed
		}
		fmt.Printf("✅ Sync completed: %s\n", summary)
		fmt.Printf("📁 All folders up to date! Log saved to %s\n", historyPath)
		return nil
	},
}

func init() {
	pairCmd.Flags().StringVar(&pairIP, "ip", "", "Phone IP address")
	pairCmd.Flags().IntVar(&pairPort, "port", client.DefaultPort, "Phone port")
	pairCmd.Flags().StringVar(&pairPIN, "pin", "", "6-digit pairing PIN")

	mountCmd.Flags().BoolVarP(&openAfterMount, "open", "o", false, "Open in file manager after mounting")
	scanCmd.Flags().DurationVar(&scanTimeout, "timeout", 3*time.Second, "Discovery scan timeout")

	syncCmd.Flags().BoolVar(&syncList, "list", false, "List configured sync folders and their mappings")
	syncCmd.Flags().StringVar(&syncMap, "map", "", "Set mapping: \"RemoteFolder=/path/to/local\"")
	syncCmd.Flags().BoolVar(&syncAllowMassDeletion, "allow-mass-deletion", false, "Allow deleting more than half of remote files/directories")

	rootCmd.AddCommand(scanCmd)
	rootCmd.AddCommand(pairCmd)
	rootCmd.AddCommand(mountCmd)
	rootCmd.AddCommand(unmountCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(syncCmd)
	rootCmd.AddCommand(daemonCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		if !errors.Is(err, errCommandFailed) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(1)
	}
}
