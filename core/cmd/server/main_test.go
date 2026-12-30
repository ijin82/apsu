package main

import (
	"errors"
	"flag"
	"io"
	"path/filepath"
	"testing"
)

func TestParseConfigDirExplicit(t *testing.T) {
	got, err := parseConfigDir([]string{"-config", "/tmp/apsu-config"}, io.Discard)
	if err != nil {
		t.Fatalf("parseConfigDir() failed: %v", err)
	}
	if got != "/tmp/apsu-config" {
		t.Fatalf("config dir = %q, want %q", got, "/tmp/apsu-config")
	}
}

func TestParseConfigDirDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := parseConfigDir(nil, io.Discard)
	if err != nil {
		t.Fatalf("parseConfigDir() failed: %v", err)
	}
	want := filepath.Join(home, ".config", "apsu")
	if got != want {
		t.Fatalf("config dir = %q, want %q", got, want)
	}
}

func TestParseConfigDirInvalidFlag(t *testing.T) {
	if _, err := parseConfigDir([]string{"-does-not-exist"}, io.Discard); err == nil {
		t.Fatal("parseConfigDir() accepted an unknown flag")
	}
}

func TestParseConfigDirHelp(t *testing.T) {
	_, err := parseConfigDir([]string{"-h"}, io.Discard)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseConfigDir(-h) error = %v, want flag.ErrHelp", err)
	}
}
