package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func runSystemctl(args ...string) ([]byte, error) {
	fullArgs := append([]string{"--user"}, args...)
	return exec.Command("systemctl", fullArgs...).CombinedOutput()
}

const systemdUnitTemplate = `[Unit]
Description=Apsu Background D-Bus Daemon
After=network.target

[Service]
Type=simple
ExecStart=%s daemon
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`

func getServicePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "apsu.service"), nil
}

var serviceCmd = &cobra.Command{
	Use:   "service",
	Short: "Manage apsu systemd user service",
}

var serviceInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install and enable apsu systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		execPath, err := os.Executable()
		if err != nil {
			return failCommand("❌ Failed to determine executable path: %v\n", err)
		}
		execPath, err = filepath.EvalSymlinks(execPath)
		if err != nil {
			return failCommand("❌ Failed to resolve executable symlinks: %v\n", err)
		}

		servicePath, err := getServicePath()
		if err != nil {
			return failCommand("❌ Failed to resolve systemd directory: %v\n", err)
		}

		content := fmt.Sprintf(systemdUnitTemplate, execPath)
		if err := os.WriteFile(servicePath, []byte(content), 0644); err != nil {
			return failCommand("❌ Failed to write unit file: %v\n", err)
		}

		if out, err := runSystemctl("daemon-reload"); err != nil {
			return failCommand("❌ Failed to reload systemd units: %v\n%s", err, string(out))
		}
		if out, err := runSystemctl("enable", "apsu.service"); err != nil {
			return failCommand("❌ Unit created at %s, but enable failed: %v\n%s", servicePath, err, string(out))
		}

		fmt.Printf("✅ Successfully installed systemd user service: %s\n", servicePath)
		fmt.Println("To start the service now, run: apsu service start")
		return nil
	},
}

var serviceUninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Stop, disable, and remove apsu systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		var failures []string
		if out, err := runSystemctl("stop", "apsu.service"); err != nil {
			failures = append(failures, strings.TrimSpace(fmt.Sprintf("stop: %v %s", err, string(out))))
		}
		if out, err := runSystemctl("disable", "apsu.service"); err != nil {
			failures = append(failures, strings.TrimSpace(fmt.Sprintf("disable: %v %s", err, string(out))))
		}

		servicePath, err := getServicePath()
		if err != nil {
			failures = append(failures, fmt.Sprintf("resolve unit path: %v", err))
		} else if err := os.Remove(servicePath); err != nil && !os.IsNotExist(err) {
			failures = append(failures, fmt.Sprintf("remove unit: %v", err))
		}
		if out, err := runSystemctl("daemon-reload"); err != nil {
			failures = append(failures, strings.TrimSpace(fmt.Sprintf("daemon-reload: %v %s", err, string(out))))
		}
		if len(failures) > 0 {
			return failCommand("❌ Failed to uninstall apsu systemd service:\n  %s\n", strings.Join(failures, "\n  "))
		}
		fmt.Println("✅ Successfully uninstalled apsu systemd service.")
		return nil
	},
}

var serviceStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start apsu systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := runSystemctl("start", "apsu.service")
		if err != nil {
			return failCommand("❌ Failed to start service: %s (%v)\n", string(out), err)
		}
		fmt.Println("✅ Started apsu systemd service.")
		return nil
	},
}

var serviceStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop apsu systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := runSystemctl("stop", "apsu.service")
		if err != nil {
			return failCommand("❌ Failed to stop service: %s (%v)\n", string(out), err)
		}
		fmt.Println("✅ Stopped apsu systemd service.")
		return nil
	},
}

var serviceRestartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart apsu systemd user service",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := runSystemctl("restart", "apsu.service")
		if err != nil {
			return failCommand("❌ Failed to restart service: %s (%v)\n", string(out), err)
		}
		fmt.Println("✅ Restarted apsu systemd service.")
		return nil
	},
}

var serviceStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show apsu systemd user service status",
	RunE: func(cmd *cobra.Command, args []string) error {
		cmdExec := exec.Command("systemctl", "--user", "status", "apsu.service")
		cmdExec.Stdout = os.Stdout
		cmdExec.Stderr = os.Stderr
		if err := cmdExec.Run(); err != nil {
			return failCommand("❌ Service status failed: %v\n", err)
		}
		return nil
	},
}

func init() {
	serviceCmd.AddCommand(serviceInstallCmd)
	serviceCmd.AddCommand(serviceUninstallCmd)
	serviceCmd.AddCommand(serviceStartCmd)
	serviceCmd.AddCommand(serviceStopCmd)
	serviceCmd.AddCommand(serviceRestartCmd)
	serviceCmd.AddCommand(serviceStatusCmd)
	rootCmd.AddCommand(serviceCmd)
}
