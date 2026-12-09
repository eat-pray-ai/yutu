// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func TestSvc_ConfigDirResolution(t *testing.T) {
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

		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("write config cred: %v", err)
		}
		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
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

	t.Run("saves new encrypted token to ConfigDir when none exists", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_CACHE_TOKEN", "")
		cfgDir := filepath.Join(xdg, "yutu")

		s := NewY2BService(WithCacheToken("", fstest.MapFS{})).(*svc)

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
		if !utils.IsEncrypted(data) {
			t.Fatal("expected saved token file to be encrypted")
		}
		plain, err := utils.Decrypt(data)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		var saved oauth2.Token
		if err := json.Unmarshal(plain, &saved); err != nil {
			t.Fatalf("Unmarshal() error = %v", err)
		}
		if saved.AccessToken != "fresh-token" {
			t.Errorf("saved AccessToken = %q, want fresh-token", saved.AccessToken)
		}

		s2 := NewY2BService(WithCacheToken("", fstest.MapFS{})).(*svc)
		if !bytes.Contains([]byte(s2.CacheToken), []byte("fresh-token")) {
			t.Errorf("reloaded CacheToken = %q, want to contain fresh-token", s2.CacheToken)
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

		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("write config cred: %v", err)
		}
		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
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

func TestSvc_SaveCredential(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CREDENTIAL", "")
	t.Setenv("YUTU_CACHE_TOKEN", "")
	keyring.MockInit()

	cred := validCredentialJSON("http://localhost:8216")
	expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
	tok := `{"access_token":"cached-token","token_type":"Bearer","expiry":"` + expiry + `"}`

	s := NewY2BService(
		WithContext(t.Context()),
		WithCredential(cred, fstest.MapFS{}),
		WithCacheToken(tok, fstest.MapFS{}),
		WithSaveCredential(true),
	)
	if _, err := s.GetService(); err != nil {
		t.Fatalf("GetService() error = %v", err)
	}

	credPath := filepath.Join(xdg, "yutu", DefaultCredentialFile)
	raw, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", credPath, err)
	}
	if !utils.IsEncrypted(raw) {
		t.Fatal("expected saved client_secret.json to be encrypted")
	}

	s2 := NewY2BService(WithCredential("", fstest.MapFS{})).(*svc)
	if s2.initErr != nil {
		t.Fatalf("reload initErr = %v", s2.initErr)
	}
	if s2.Credential != cred {
		t.Errorf("reloaded Credential = %q, want %q", s2.Credential, cred)
	}
}
