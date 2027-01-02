package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"apsu/core/internal/auth"
	"apsu/core/internal/discovery"
	"apsu/core/internal/server"
	"apsu/core/internal/storage"
)

func defaultConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(string(filepath.Separator), ".config", "apsu")
	}
	return filepath.Join(home, ".config", "apsu")
}

func parseConfigDir(args []string, stderr io.Writer) (string, error) {
	flags := flag.NewFlagSet("apsu-core-server", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configDir := flags.String("config", "", "Path to config dir")
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if *configDir == "" {
		return defaultConfigDir(), nil
	}
	return *configDir, nil
}

func main() {
	configDir, err := parseConfigDir(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	store, err := storage.NewManager(configDir)
	if err != nil {
		log.Fatalf("Failed to init storage: %v", err)
	}

	pairingMgr := auth.NewPairingManager(store)
	srv := server.NewServer(store, pairingMgr)
	broadcaster := discovery.NewBroadcaster()
	srv.SetTLSStateChangeHandler(func() {
		cfg := store.GetConfig()
		if err := broadcaster.StartSecure(cfg.ServerName, srv.Port(), srv.TLSPort(), srv.CertFingerprint()); err != nil {
			log.Printf("Failed to refresh Apsu mDNS advertisement: %v", err)
			srv.SetDiscoveryError(err)
		} else {
			srv.SetDiscoveryError(nil)
		}
	})

	if err := srv.Start(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	cfg := store.GetConfig()
	if err := broadcaster.StartSecure(cfg.ServerName, srv.Port(), srv.TLSPort(), srv.CertFingerprint()); err != nil {
		log.Printf("Failed to advertise Apsu via mDNS: %v", err)
		srv.SetDiscoveryError(err)
	} else {
		srv.SetDiscoveryError(nil)
	}

	fmt.Printf("Apsu core server running on port %d\n", srv.Port())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	broadcaster.Stop()
	_ = srv.Stop()
}
