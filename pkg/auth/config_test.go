// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"encoding/json/v2"
	"errors"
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

func credentialJSONWithClientID(clientID string) string {
	cred := map[string]map[string]any{
		"installed": {
			"client_id":                   clientID,
			"project_id":                  "test-project",
			"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
			"token_uri":                   "https://oauth2.googleapis.com/token",
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"client_secret":               "test-secret",
			"redirect_uris":               []string{"http://localhost"},
		},
	}
	b, _ := json.Marshal(cred)
	return string(b)
}

func TestSvc_ConfigDirResolution(t *testing.T) {
	cfgCred := credentialJSONWithClientID("from-config-dir")
	cwdCred := credentialJSONWithClientID("from-cwd")
	cfgToken := `{"access_token":"token-from-config-dir"}`
	cwdToken := `{"access_token":"token-from-cwd"}`

	t.Run("prefers ConfigDir over CWD", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")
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
			WithToken("", cwdFS),
		).(*svc)

		if s.credErr != nil {
			t.Fatalf("unexpected credErr: %v", s.credErr)
		}
		if s.oauthConfig == nil || s.oauthConfig.ClientID != "from-config-dir" {
			t.Errorf("oauthConfig = %+v, want ClientID from-config-dir", s.oauthConfig)
		}
		if s.token == nil || s.token.AccessToken != "token-from-config-dir" {
			t.Errorf("token = %+v, want token-from-config-dir", s.token)
		}
	})

	t.Run("falls back to CWD when ConfigDir is empty", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		cwdFS := fstest.MapFS{
			DefaultCredentialFile: &fstest.MapFile{Data: []byte(cwdCred)},
			DefaultTokenFile:      &fstest.MapFile{Data: []byte(cwdToken)},
		}

		s := NewY2BService(
			WithCredential("", cwdFS),
			WithToken("", cwdFS),
		).(*svc)

		if s.credErr != nil {
			t.Fatalf("unexpected credErr: %v", s.credErr)
		}
		if s.oauthConfig == nil || s.oauthConfig.ClientID != "from-cwd" {
			t.Errorf("oauthConfig = %+v, want ClientID from-cwd", s.oauthConfig)
		}
		if s.token == nil || s.token.AccessToken != "token-from-cwd" {
			t.Errorf("token = %+v, want token-from-cwd", s.token)
		}
	})

	t.Run("saves new encrypted token to ConfigDir when none exists", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")
		cfgDir := filepath.Join(xdg, "yutu")

		wantPath := filepath.Join(cfgDir, DefaultTokenFile)
		if err := saveEncryptedFile([]byte(`{"access_token":"fresh-token"}`), DefaultTokenFile, saveTokenFailed); err != nil {
			t.Fatalf("saveEncryptedFile() error = %v", err)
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

		s2 := NewY2BService(WithToken("", fstest.MapFS{})).(*svc)
		if s2.token == nil || s2.token.AccessToken != "fresh-token" {
			t.Errorf("reloaded token = %+v, want fresh-token", s2.token)
		}
	})

	t.Run("env vars override ConfigDir", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		cfgDir := filepath.Join(xdg, "yutu")
		envCred := credentialJSONWithClientID("from-env")
		envToken := `{"access_token":"token-from-env"}`
		t.Setenv("YUTU_CREDENTIAL", envCred)
		t.Setenv("YUTU_TOKEN", envToken)

		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("write config cred: %v", err)
		}
		if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
			t.Fatalf("write config token: %v", err)
		}

		s := NewY2BService(
			WithCredential("", fstest.MapFS{}),
			WithToken("", fstest.MapFS{}),
		).(*svc)

		if s.oauthConfig == nil || s.oauthConfig.ClientID != "from-env" {
			t.Errorf("oauthConfig = %+v, want ClientID from-env", s.oauthConfig)
		}
		if s.token == nil || s.token.AccessToken != "token-from-env" {
			t.Errorf("token = %+v, want token-from-env", s.token)
		}
	})

	t.Run("returns clear error when credential missing everywhere", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		cfgDir := filepath.Join(xdg, "yutu")

		s := NewY2BService(WithCredential("", fstest.MapFS{})).(*svc)
		if s.credErr == nil {
			t.Fatal("expected credErr when credential missing, got nil")
		}
		if !strings.Contains(s.credErr.Error(), cfgDir) {
			t.Errorf("credErr = %q, want to mention config dir %q", s.credErr.Error(), cfgDir)
		}
	})

	t.Run("encrypted credential with missing key reports decrypt error not not-found", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		keyring.MockInit()

		credPath := filepath.Join(xdg, "yutu", DefaultCredentialFile)
		if err := utils.WriteEncryptedFile(credPath, []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile() error = %v", err)
		}
		if err := utils.DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}

		s := NewY2BService(WithCredential("", fstest.MapFS{})).(*svc)
		if s.credErr == nil {
			t.Fatal("expected credErr when encryption key missing, got nil")
		}
		if strings.Contains(s.credErr.Error(), "not found in") {
			t.Errorf("credErr = %q, should report missing encryption key, not missing file", s.credErr.Error())
		}
	})
}

func TestSvc_SaveCredential(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CREDENTIAL", "")
	t.Setenv("YUTU_TOKEN", "")
	keyring.MockInit()

	cred := validCredentialJSON("http://localhost:8216")
	expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
	tok := `{"access_token":"cached-token","token_type":"Bearer","expiry":"` + expiry + `"}`

	s := NewY2BService(
		WithContext(t.Context()),
		WithCredential(cred, fstest.MapFS{}),
		WithToken(tok, fstest.MapFS{}),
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
	if s2.credErr != nil {
		t.Fatalf("reload credErr = %v", s2.credErr)
	}
	if string(s2.credData) != cred {
		t.Errorf("reloaded credData = %q, want %q", s2.credData, cred)
	}
}

func TestSvc_StatusAndLogout_KeyBackend(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CREDENTIAL", "")
	t.Setenv("YUTU_TOKEN", "")
	t.Chdir(t.TempDir())

	keyring.MockInitWithError(errors.New("keyring unavailable"))
	t.Cleanup(keyring.MockInit)

	cfgDir := filepath.Join(xdg, "yutu")
	credPath := filepath.Join(cfgDir, DefaultCredentialFile)
	tokPath := filepath.Join(cfgDir, DefaultTokenFile)
	keyPath := filepath.Join(cfgDir, ".key")

	if err := utils.WriteEncryptedFile(credPath, []byte(validCredentialJSON("http://localhost")), 0o600); err != nil {
		t.Fatalf("WriteEncryptedFile(cred) error = %v", err)
	}
	if err := utils.WriteEncryptedFile(tokPath, []byte(`{"access_token":"file-key-token"}`), 0o600); err != nil {
		t.Fatalf("WriteEncryptedFile(tok) error = %v", err)
	}

	st, err := NewY2BService(
		WithContext(t.Context()),
		WithCredential("", nil),
		WithToken("", nil),
	).Status()
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if st.Credential != credPath || !st.CredentialEncrypted || st.Token != tokPath || !st.TokenEncrypted {
		t.Errorf("Status() = %+v, want encrypted config files", st)
	}

	var out bytes.Buffer
	err = NewY2BService(
		WithContext(t.Context()),
		WithToken("", nil),
		WithIO(nil, &out),
	).Logout()
	if err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	outStr := out.String()
	if !strings.Contains(outStr, tokPath) {
		t.Errorf("Logout() output missing %q:\n%s", tokPath, outStr)
	}
	if _, statErr := os.Stat(tokPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("expected token file deleted, stat err = %v", statErr)
	}
	if _, statErr := os.Stat(credPath); statErr != nil {
		t.Errorf("expected encrypted client secret preserved, stat err = %v", statErr)
	}
	if _, statErr := os.Stat(keyPath); statErr != nil {
		t.Errorf("expected fallback .key file preserved, stat err = %v", statErr)
	}
}
