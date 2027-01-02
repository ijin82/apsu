package mount

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const fakeCommandScript = `#!/bin/sh
if [ -n "${FAKE_LOG:-}" ]; then printf '%s\n' "$*" >> "$FAKE_LOG"; fi
if [ -n "${FAKE_STDIN:-}" ]; then cat >> "$FAKE_STDIN"; fi
if [ -n "${FAKE_ENV_LOG:-}" ]; then printf '%s\n' "${APSU_WEBDAV_TOKEN:-}" > "$FAKE_ENV_LOG"; fi
if [ -n "${FAKE_OUTPUT:-}" ]; then printf '%s' "$FAKE_OUTPUT"; fi
exit "${FAKE_EXIT:-0}"
`

func requireShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake command scripts require a Unix shell")
	}
}

func installFakeCommands(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(fakeCommandScript), 0755); err != nil {
			t.Fatalf("failed to write fake command %s: %v", name, err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read fake command log: %v", err)
	}
	return string(data)
}

func TestLinuxMounterMount(t *testing.T) {
	requireShell(t)
	installFakeCommands(t, "gio")

	tests := []struct {
		name      string
		exit      string
		output    string
		wantErr   string
		wantStdin string
	}{
		{name: "success", exit: "0", wantStdin: "secret-token\n"},
		{name: "already mounted", exit: "1", output: "already mounted"},
		{name: "failure", exit: "1", output: "boom", wantErr: "gio mount failed: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "log")
			stdinPath := filepath.Join(t.TempDir(), "stdin")
			t.Setenv("FAKE_LOG", logPath)
			t.Setenv("FAKE_STDIN", stdinPath)
			t.Setenv("FAKE_EXIT", tt.exit)
			t.Setenv("FAKE_OUTPUT", tt.output)

			m := &linuxMounter{}
			err := m.Mount("192.168.1.5", 8484, "secret-token")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Mount() error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Mount() unexpected error: %v", err)
			}

			logText := readLog(t, logPath)
			if !strings.Contains(logText, "mount dav://apsu@192.168.1.5:8484/") {
				t.Fatalf("Mount() args = %q", logText)
			}
			if tt.wantStdin != "" {
				stdin, err := os.ReadFile(stdinPath)
				if err != nil {
					t.Fatalf("failed to read fake stdin: %v", err)
				}
				if string(stdin) != tt.wantStdin {
					t.Fatalf("Mount() stdin = %q, want %q", string(stdin), tt.wantStdin)
				}
			}
		})
	}
}

func TestLinuxMounterUnmount(t *testing.T) {
	requireShell(t)
	installFakeCommands(t, "gio")

	tests := []struct {
		name    string
		exit    string
		output  string
		wantErr string
	}{
		{name: "success", exit: "0"},
		{name: "not mounted repeatedly", exit: "1", output: "not mounted"},
		{name: "busy", exit: "1", output: "device busy", wantErr: "device busy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "log")
			t.Setenv("FAKE_LOG", logPath)
			t.Setenv("FAKE_STDIN", "")
			t.Setenv("FAKE_EXIT", tt.exit)
			t.Setenv("FAKE_OUTPUT", tt.output)

			m := &linuxMounter{}
			err := m.Unmount("192.168.1.5", 8484)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Unmount() error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Unmount() unexpected error: %v", err)
			}

			logText := readLog(t, logPath)
			if !strings.Contains(logText, "mount -u -f dav://apsu@192.168.1.5:8484/") {
				t.Fatalf("Unmount() did not try the Apsu URI: %q", logText)
			}
			if tt.name == "not mounted repeatedly" {
				if !strings.Contains(logText, "dav://192.168.1.5:8484/") {
					t.Fatalf("Unmount() did not try the generic URI: %q", logText)
				}
				if strings.Contains(logText, "dav://qsync@") {
					t.Fatalf("Unmount() still tries the removed qSync URI: %q", logText)
				}
			}
		})
	}
}

func TestLinuxMounterIsMounted(t *testing.T) {
	requireShell(t)
	installFakeCommands(t, "gio")

	tests := []struct {
		name    string
		exit    string
		output  string
		want    bool
		wantErr bool
	}{
		{name: "full URI", exit: "0", output: "dav://apsu@192.168.1.5:8484/", want: true},
		{name: "host field", exit: "0", output: "host=192.168.1.5", want: true},
		{name: "not mounted", exit: "0", output: "dav://10.0.0.1:8484/", want: false},
		{name: "command failure", exit: "1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("FAKE_LOG", filepath.Join(t.TempDir(), "log"))
			t.Setenv("FAKE_STDIN", "")
			t.Setenv("FAKE_EXIT", tt.exit)
			t.Setenv("FAKE_OUTPUT", tt.output)

			m := &linuxMounter{}
			got, err := m.IsMounted("192.168.1.5", 8484)
			if tt.wantErr {
				if err == nil {
					t.Fatal("IsMounted() succeeded despite command failure")
				}
				return
			}
			if err != nil {
				t.Fatalf("IsMounted() failed: %v", err)
			}
			if got != tt.want {
				t.Fatalf("IsMounted() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLinuxMounterOpenInFileManager(t *testing.T) {
	requireShell(t)

	t.Run("gio success", func(t *testing.T) {
		installFakeCommands(t, "gio")
		logPath := filepath.Join(t.TempDir(), "log")
		t.Setenv("FAKE_LOG", logPath)
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		t.Setenv("FAKE_OUTPUT", "")
		m := &linuxMounter{}
		if err := m.OpenInFileManager("192.168.1.5", 8484); err != nil {
			t.Fatalf("OpenInFileManager() failed: %v", err)
		}
		// The process is started asynchronously; wait briefly for the fake to log.
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			if data, err := os.ReadFile(logPath); err == nil && strings.Contains(string(data), "open dav://apsu@192.168.1.5:8484/") {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		logText, _ := os.ReadFile(logPath)
		t.Fatalf("OpenInFileManager() did not use gio open: %q", string(logText))
	})

	t.Run("xdg-open fallback", func(t *testing.T) {
		dir := t.TempDir()
		fakePath := filepath.Join(dir, "xdg-open")
		if err := os.WriteFile(fakePath, []byte(fakeCommandScript), 0755); err != nil {
			t.Fatalf("failed to write fake xdg-open: %v", err)
		}
		// Only the fake directory is on PATH, so executing "gio" fails to start.
		t.Setenv("PATH", dir)
		t.Setenv("FAKE_LOG", filepath.Join(t.TempDir(), "log"))
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		t.Setenv("FAKE_OUTPUT", "")
		m := &linuxMounter{}
		if err := m.OpenInFileManager("192.168.1.5", 8484); err != nil {
			t.Fatalf("OpenInFileManager() fallback failed: %v", err)
		}
	})

	t.Run("no file manager available", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		m := &linuxMounter{}
		if err := m.OpenInFileManager("192.168.1.5", 8484); err == nil {
			t.Fatal("OpenInFileManager() succeeded without gio or xdg-open")
		}
	})
}

func TestDarwinMounter(t *testing.T) {
	requireShell(t)
	installFakeCommands(t, "osascript", "diskutil", "mount", "open")

	t.Run("mount success", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "log")
		envLogPath := filepath.Join(t.TempDir(), "env")
		t.Setenv("FAKE_LOG", logPath)
		t.Setenv("FAKE_ENV_LOG", envLogPath)
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		t.Setenv("FAKE_OUTPUT", "")
		m := &darwinMounter{}
		if err := m.Mount("192.168.1.5", 8484, "secret-token"); err != nil {
			t.Fatalf("Mount() failed: %v", err)
		}
		logText := readLog(t, logPath)
		if !strings.Contains(logText, "mount volume") || !strings.Contains(logText, "system attribute") {
			t.Fatalf("Mount() args = %q", logText)
		}
		if strings.Contains(logText, "secret-token") {
			t.Fatalf("Mount() leaked the token in argv: %q", logText)
		}
		envToken, err := os.ReadFile(envLogPath)
		if err != nil {
			t.Fatalf("failed to read fake env log: %v", err)
		}
		if strings.TrimSpace(string(envToken)) != "secret-token" {
			t.Fatalf("Mount() env token = %q", string(envToken))
		}
	})

	t.Run("mount failure", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "1")
		t.Setenv("FAKE_OUTPUT", "mount failed")
		m := &darwinMounter{}
		if err := m.Mount("192.168.1.5", 8484, "token"); err == nil {
			t.Fatal("Mount() succeeded despite osascript failure")
		}
	})

	t.Run("unmount", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "log")
		t.Setenv("FAKE_LOG", logPath)
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		t.Setenv("FAKE_OUTPUT", "")
		m := &darwinMounter{}
		if err := m.Unmount("192.168.1.5", 8484); err != nil {
			t.Fatalf("Unmount() failed: %v", err)
		}
		if logText := readLog(t, logPath); !strings.Contains(logText, "unmount /Volumes/Apsu") {
			t.Fatalf("Unmount() args = %q", logText)
		}
	})

	t.Run("is mounted", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_OUTPUT", "192.168.1.5:8484 on /Volumes/Apsu")
		m := &darwinMounter{}
		got, err := m.IsMounted("192.168.1.5", 8484)
		if err != nil || !got {
			t.Fatalf("IsMounted() = %v, err=%v", got, err)
		}
		t.Setenv("FAKE_OUTPUT", "other")
		got, err = m.IsMounted("192.168.1.5", 8484)
		if err != nil || got {
			t.Fatalf("IsMounted() for another mount = %v, err=%v", got, err)
		}
		t.Setenv("FAKE_EXIT", "1")
		if _, err := m.IsMounted("192.168.1.5", 8484); err == nil {
			t.Fatal("IsMounted() succeeded despite command failure")
		}
	})

	t.Run("open in file manager", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		m := &darwinMounter{}
		if err := m.OpenInFileManager("192.168.1.5", 8484); err != nil {
			t.Fatalf("OpenInFileManager() failed: %v", err)
		}
		t.Setenv("FAKE_EXIT", "1")
		if err := m.OpenInFileManager("192.168.1.5", 8484); err == nil {
			t.Fatal("OpenInFileManager() succeeded despite open failure")
		}
	})
}

func TestWindowsMounter(t *testing.T) {
	requireShell(t)
	installFakeCommands(t, "net", "explorer.exe")

	t.Run("mount success", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "log")
		stdinPath := filepath.Join(t.TempDir(), "stdin")
		t.Setenv("FAKE_LOG", logPath)
		t.Setenv("FAKE_STDIN", stdinPath)
		t.Setenv("FAKE_EXIT", "0")
		t.Setenv("FAKE_OUTPUT", "")
		m := &windowsMounter{}
		if err := m.Mount("192.168.1.5", 8484, "secret-token"); err != nil {
			t.Fatalf("Mount() failed: %v", err)
		}
		logText := readLog(t, logPath)
		if !strings.Contains(logText, "use * http://192.168.1.5:8484/ * /user:apsu") {
			t.Fatalf("Mount() args = %q", logText)
		}
		stdin, err := os.ReadFile(stdinPath)
		if err != nil || string(stdin) != "secret-token\r\n" {
			t.Fatalf("Mount() stdin = %q, err=%v", string(stdin), err)
		}
	})

	t.Run("mount failure", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "1")
		m := &windowsMounter{}
		if err := m.Mount("192.168.1.5", 8484, "token"); err == nil {
			t.Fatal("Mount() succeeded despite net failure")
		}
	})

	t.Run("unmount", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "log")
		t.Setenv("FAKE_LOG", logPath)
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		m := &windowsMounter{}
		if err := m.Unmount("192.168.1.5", 8484); err != nil {
			t.Fatalf("Unmount() failed: %v", err)
		}
		if logText := readLog(t, logPath); !strings.Contains(logText, "use http://192.168.1.5:8484/ /delete /y") {
			t.Fatalf("Unmount() args = %q", logText)
		}
	})

	t.Run("is mounted", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_OUTPUT", "OK 192.168.1.5:8484")
		m := &windowsMounter{}
		got, err := m.IsMounted("192.168.1.5", 8484)
		if err != nil || !got {
			t.Fatalf("IsMounted() = %v, err=%v", got, err)
		}
		t.Setenv("FAKE_OUTPUT", "other")
		got, err = m.IsMounted("192.168.1.5", 8484)
		if err != nil || got {
			t.Fatalf("IsMounted() for another mount = %v, err=%v", got, err)
		}
		t.Setenv("FAKE_EXIT", "1")
		if _, err := m.IsMounted("192.168.1.5", 8484); err == nil {
			t.Fatal("IsMounted() succeeded despite net failure")
		}
	})

	t.Run("open in file manager", func(t *testing.T) {
		t.Setenv("FAKE_STDIN", "")
		t.Setenv("FAKE_EXIT", "0")
		m := &windowsMounter{}
		if err := m.OpenInFileManager("192.168.1.5", 8484); err != nil {
			t.Fatalf("OpenInFileManager() failed: %v", err)
		}
		t.Setenv("FAKE_EXIT", "1")
		if err := m.OpenInFileManager("192.168.1.5", 8484); err == nil {
			t.Fatal("OpenInFileManager() succeeded despite explorer failure")
		}
	})
}

func TestGetMounter(t *testing.T) {
	if got := GetMounter(); got == nil {
		t.Fatal("GetMounter() returned nil")
	}
}
