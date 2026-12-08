// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package pkg

import (
	"errors"
	"os"
	"testing"
)

func TestInitLogger(t *testing.T) {
	tests := []struct {
		name  string
		level string
	}{
		{"debug", "debug"},
		{"info", "info"},
		{"warn", "warn"},
		{"error", "error"},
		{"DEBUG uppercase", "DEBUG"},
		{"INFO uppercase", "INFO"},
		{"WARN uppercase", "WARN"},
		{"ERROR uppercase", "ERROR"},
		{"default", ""},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				t.Setenv("YUTU_LOG_LEVEL", tt.level)
				initLogger()
				if logger == nil {
					t.Error("logger is nil")
				}
			},
		)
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

	tests := []struct {
		name    string
		envVal  string
		wantDir string
	}{
		{
			name:    "with env var",
			envVal:  wd,
			wantDir: wd,
		},
		{
			name:    "without env var",
			envVal:  "",
			wantDir: wd,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				t.Setenv("YUTU_ROOT", tt.envVal)
				if tt.envVal == "" {
					_ = os.Unsetenv("YUTU_ROOT")
				}
				initRootDir()
				if RootDir == nil {
					t.Fatal("RootDir is nil")
				}
				if *RootDir != tt.wantDir {
					t.Errorf("RootDir = %q, want %q", *RootDir, tt.wantDir)
				}
				if Root == nil {
					t.Error("Root is nil")
				}
			},
		)
	}
}

func TestOpenFile(t *testing.T) {
	tests := []struct {
		name      string
		file      string
		wantBlock bool
	}{
		{"json file", "client_secret.json", true},
		{"token file", "youtube.token.json", true},
		{"env file", ".env", true},
		{"key file", "id_rsa.key", true},
		{"pem file", "server.pem", true},
		{"crt file", "tls.crt", true},
		{"cert file", "client.cert", true},
		{"pfx file", "bundle.pfx", true},
		{"p12 file", "cert.p12", true},
		{"uppercase JSON", "SECRET.JSON", true},
		{"valid mp4", "video.mp4", false},
		{"valid srt", "caption.srt", false},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				_, err := OpenFile(tt.file)
				if tt.wantBlock && !errors.Is(err, ErrBlockedFile) {
					t.Errorf(
						"OpenFile(%q) error = %v, want ErrBlockedFile", tt.file, err,
					)
				}
				if !tt.wantBlock && errors.Is(err, ErrBlockedFile) {
					t.Errorf("OpenFile(%q) blocked unexpectedly", tt.file)
				}
			},
		)
	}
}
