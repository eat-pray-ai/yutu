// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package pkg

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestInitLogger(t *testing.T) {
	origLogger := logger
	origDefault := slog.Default()
	t.Cleanup(func() {
		logger = origLogger
		slog.SetDefault(origDefault)
	})

	tests := []struct {
		name      string
		level     string
		unset     bool
		wantLevel slog.Level
	}{
		{"debug", "debug", false, slog.LevelDebug},
		{"DEBUG uppercase", "DEBUG", false, slog.LevelDebug},
		{"info", "info", false, slog.LevelInfo},
		{"warn", "warn", false, slog.LevelWarn},
		{"error", "error", false, slog.LevelError},
		{"default unset", "", true, slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YUTU_LOG_LEVEL", tt.level)
			if tt.unset {
				_ = os.Unsetenv("YUTU_LOG_LEVEL")
			}
			initLogger()
			if logger == nil {
				t.Fatal("logger is nil")
			}
			if !logger.Enabled(t.Context(), tt.wantLevel) {
				t.Errorf("logger does not enable %v", tt.wantLevel)
			}
			if tt.wantLevel > slog.LevelDebug && logger.Enabled(t.Context(), tt.wantLevel-1) {
				t.Errorf("logger unexpectedly enables level below %v", tt.wantLevel)
			}
		})
	}
}

func TestInitRootDir(t *testing.T) {
	origRootDir := RootDir
	origRoot := Root
	t.Cleanup(func() {
		RootDir = origRootDir
		Root = origRoot
	})

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	envDir := t.TempDir()

	tests := []struct {
		name    string
		envVal  string
		wantDir string
	}{
		{name: "with env var", envVal: envDir, wantDir: envDir},
		{name: "without env var", envVal: "", wantDir: wd},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YUTU_ROOT", tt.envVal)
			if tt.envVal == "" {
				_ = os.Unsetenv("YUTU_ROOT")
			}
			initRootDir()
			if Root != nil {
				opened := Root
				t.Cleanup(func() { _ = opened.Close() })
			}
			if RootDir == nil || *RootDir != tt.wantDir {
				t.Errorf("RootDir = %v, want %q", RootDir, tt.wantDir)
			}
			if Root == nil {
				t.Error("Root is nil")
			}
		})
	}
}

func TestOpenFile(t *testing.T) {
	tmpDir := t.TempDir()
	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	origRoot := Root
	Root = root
	t.Cleanup(func() {
		Root = origRoot
		_ = root.Close()
	})
	if err := os.WriteFile(filepath.Join(tmpDir, "video.mp4"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		file      string
		wantBlock bool
	}{
		{"json file", "client_secret.json", true},
		{"env file", ".env", true},
		{"key file", "id_rsa.key", true},
		{"pem file", "server.pem", true},
		{"crt file", "tls.crt", true},
		{"cert file", "client.cert", true},
		{"pfx file", "bundle.pfx", true},
		{"p12 file", "cert.p12", true},
		{"uppercase JSON", "SECRET.JSON", true},
		{"allowed mp4", "video.mp4", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := OpenFile(tt.file)
			if f != nil {
				_ = f.Close()
			}
			if tt.wantBlock {
				if !errors.Is(err, ErrBlockedFile) {
					t.Errorf("OpenFile(%q) error = %v, want ErrBlockedFile", tt.file, err)
				}
				return
			}
			if err != nil {
				t.Errorf("OpenFile(%q) unexpected error = %v", tt.file, err)
			}
		})
	}
}
