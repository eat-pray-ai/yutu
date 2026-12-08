// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"golang.org/x/oauth2"
)

func TestConfigDir(t *testing.T) {
	t.Run("XDG_CONFIG_HOME override", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)

		want := filepath.Join(xdg, "yutu")
		if got := ConfigDir(); got != want {
			t.Errorf("ConfigDir() = %q, want %q", got, want)
		}
	})

	t.Run("defaults to ~/.config/yutu", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		want := filepath.Join(home, ".config", "yutu")
		if got := ConfigDir(); got != want {
			t.Errorf("ConfigDir() = %q, want %q", got, want)
		}
	})
}

func TestWriteFileAtomic(t *testing.T) {
	t.Run("creates parent dirs and writes with 0600", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "nested", "yutu", "youtube.token.json")
		payload := []byte(`{"access_token":"atomic-token"}`)

		if err := WriteFileAtomic(target, payload, 0o600); err != nil {
			t.Fatalf("WriteFileAtomic() error = %v", err)
		}

		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		if string(got) != string(payload) {
			t.Errorf("file content = %q, want %q", got, payload)
		}

		if runtime.GOOS != "windows" {
			info, err := os.Stat(target)
			if err != nil {
				t.Fatalf("Stat(file) error = %v", err)
			}
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Errorf("file perm = %04o, want 0600", perm)
			}

			dirInfo, err := os.Stat(filepath.Dir(target))
			if err != nil {
				t.Fatalf("Stat(dir) error = %v", err)
			}
			if perm := dirInfo.Mode().Perm(); perm != 0o700 {
				t.Errorf("dir perm = %04o, want 0700", perm)
			}
		}

		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatalf("ReadDir() error = %v", err)
		}
		if len(entries) != 1 || entries[0].Name() != "youtube.token.json" {
			t.Errorf("unexpected leftover files in dir: %v", entries)
		}
	})

	t.Run("concurrent writes never corrupt file", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "youtube.token.json")
		const workers = 16

		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for i := range workers {
			wg.Go(func() {
				tok := &oauth2.Token{
					AccessToken: fmt.Sprintf("token-%02d-%s", i, strings.Repeat("x", 128)),
					TokenType:   "Bearer",
				}
				data, err := json.Marshal(tok)
				if err != nil {
					errs <- err
					return
				}
				if err := WriteFileAtomic(target, data, 0o600); err != nil {
					errs <- err
				}
			})
		}
		wg.Wait()
		close(errs)

		for err := range errs {
			t.Fatalf("concurrent WriteFileAtomic() error = %v", err)
		}

		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		var tok oauth2.Token
		if err := json.Unmarshal(data, &tok); err != nil {
			t.Fatalf("final file is corrupted JSON: %v (content: %q)", err, data)
		}
		if !strings.HasPrefix(tok.AccessToken, "token-") {
			t.Errorf("unexpected AccessToken = %q", tok.AccessToken)
		}

		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatalf("ReadDir() error = %v", err)
		}
		if len(entries) != 1 {
			t.Errorf("expected 1 file after concurrent writes, got %d", len(entries))
		}
	})
}

func TestCredentialAndTokenResolution_ConfigDirAndFallback(t *testing.T) {
	cfgCred := `{"client_id":"from-config-dir"}`
	cwdCred := `{"client_id":"from-cwd"}`
	cfgToken := `{"access_token":"token-from-config-dir"}`
	cwdToken := `{"access_token":"token-from-cwd"}`

	t.Run("prefers ConfigDir over CWD", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_CACHE_TOKEN", "")
		cfgDir := filepath.Join(xdg, "yutu")

		if err := WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("write config cred: %v", err)
		}
		if err := WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
			t.Fatalf("write config token: %v", err)
		}

		cwdFS := fstest.MapFS{
			DefaultCredentialFile: &fstest.MapFile{Data: []byte(cwdCred)},
			DefaultTokenFile:      &fstest.MapFile{Data: []byte(cwdToken)},
		}

		s := NewY2BService(
			WithCredential("", cwdFS),
			WithCacheToken("", cwdFS),
		).(*svc)

		if s.initErr != nil {
			t.Fatalf("unexpected initErr: %v", s.initErr)
		}
		if s.Credential != cfgCred {
			t.Errorf("Credential = %q, want %q", s.Credential, cfgCred)
		}
		if s.CacheToken != cfgToken {
			t.Errorf("CacheToken = %q, want %q", s.CacheToken, cfgToken)
		}
		if s.tokenFile != filepath.Join(cfgDir, DefaultTokenFile) {
			t.Errorf("tokenFile = %q, want %q", s.tokenFile, filepath.Join(cfgDir, DefaultTokenFile))
		}
	})

	t.Run("falls back to CWD when ConfigDir is empty", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_CACHE_TOKEN", "")

		cwdFS := fstest.MapFS{
			DefaultCredentialFile: &fstest.MapFile{Data: []byte(cwdCred)},
			DefaultTokenFile:      &fstest.MapFile{Data: []byte(cwdToken)},
		}

		s := NewY2BService(
			WithCredential("", cwdFS),
			WithCacheToken("", cwdFS),
		).(*svc)

		if s.initErr != nil {
			t.Fatalf("unexpected initErr: %v", s.initErr)
		}
		if s.Credential != cwdCred {
			t.Errorf("Credential = %q, want %q", s.Credential, cwdCred)
		}
		if s.CacheToken != cwdToken {
			t.Errorf("CacheToken = %q, want %q", s.CacheToken, cwdToken)
		}
	})

	t.Run("saves new token to ConfigDir when none exists", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_CACHE_TOKEN", "")
		cfgDir := filepath.Join(xdg, "yutu")

		emptyFS := fstest.MapFS{}
		s := NewY2BService(WithCacheToken("", emptyFS)).(*svc)

		wantPath := filepath.Join(cfgDir, DefaultTokenFile)
		if s.tokenFile != wantPath {
			t.Fatalf("tokenFile = %q, want %q", s.tokenFile, wantPath)
		}

		if err := s.saveToken(&oauth2.Token{AccessToken: "fresh-token"}); err != nil {
			t.Fatalf("saveToken() error = %v", err)
		}

		data, err := os.ReadFile(wantPath)
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", wantPath, err)
		}
		var saved oauth2.Token
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatalf("Unmarshal() error = %v", err)
		}
		if saved.AccessToken != "fresh-token" {
			t.Errorf("saved AccessToken = %q, want fresh-token", saved.AccessToken)
		}
	})

	t.Run("env vars override ConfigDir", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		cfgDir := filepath.Join(xdg, "yutu")
		envCred := `{"client_id":"from-env"}`
		envToken := `{"access_token":"token-from-env"}`
		t.Setenv("YUTU_CREDENTIAL", envCred)
		t.Setenv("YUTU_CACHE_TOKEN", envToken)

		if err := WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("write config cred: %v", err)
		}
		if err := WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
			t.Fatalf("write config token: %v", err)
		}

		s := NewY2BService(
			WithCredential("", fstest.MapFS{}),
			WithCacheToken("", fstest.MapFS{}),
		).(*svc)

		if s.Credential != envCred {
			t.Errorf("Credential = %q, want %q", s.Credential, envCred)
		}
		if s.CacheToken != envToken {
			t.Errorf("CacheToken = %q, want %q", s.CacheToken, envToken)
		}
	})

	t.Run("returns clear error when credential missing everywhere", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		cfgDir := filepath.Join(xdg, "yutu")

		s := NewY2BService(WithCredential("", fstest.MapFS{})).(*svc)
		if s.initErr == nil {
			t.Fatal("expected initErr when credential missing, got nil")
		}
		if !strings.Contains(s.initErr.Error(), cfgDir) {
			t.Errorf("initErr = %q, want to mention config dir %q", s.initErr.Error(), cfgDir)
		}
	})
}
