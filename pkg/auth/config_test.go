// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func TestSvc_ConfigDirResolution(t *testing.T) {
	cfgCred := credentialJSON("from-config-dir", "http://localhost", "https://oauth2.googleapis.com/token")
	cwdCred := credentialJSON("from-cwd", "http://localhost", "https://oauth2.googleapis.com/token")
	envCred := credentialJSON("from-env", "http://localhost", "https://oauth2.googleapis.com/token")
	cfgToken := `{"access_token":"token-from-config-dir"}`
	cwdToken := `{"access_token":"token-from-cwd"}`
	envToken := `{"access_token":"token-from-env"}`

	precedenceTests := []struct {
		name         string
		writeCfg     bool
		writeCwd     bool
		envCred      string
		envToken     string
		wantClientID string
		wantToken    string
	}{
		{
			name:         "prefers ConfigDir over CWD",
			writeCfg:     true,
			writeCwd:     true,
			wantClientID: "from-config-dir",
			wantToken:    "token-from-config-dir",
		},
		{
			name:         "falls back to CWD when ConfigDir is empty",
			writeCwd:     true,
			wantClientID: "from-cwd",
			wantToken:    "token-from-cwd",
		},
		{
			name:         "env vars override ConfigDir",
			writeCfg:     true,
			envCred:      envCred,
			envToken:     envToken,
			wantClientID: "from-env",
			wantToken:    "token-from-env",
		},
	}

	for _, tt := range precedenceTests {
		t.Run(tt.name, func(t *testing.T) {
			cfgDir := isolateAuthEnv(t)
			if tt.envCred != "" {
				t.Setenv("YUTU_CREDENTIAL", tt.envCred)
			}
			if tt.envToken != "" {
				t.Setenv("YUTU_TOKEN", tt.envToken)
			}
			if tt.writeCfg {
				if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultCredentialFile), []byte(cfgCred), 0o600); err != nil {
					t.Fatalf("write config cred: %v", err)
				}
				if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
					t.Fatalf("write config token: %v", err)
				}
			}
			cwdFS := fstest.MapFS{}
			if tt.writeCwd {
				cwdFS[DefaultCredentialFile] = &fstest.MapFile{Data: []byte(cwdCred)}
				cwdFS[DefaultTokenFile] = &fstest.MapFile{Data: []byte(cwdToken)}
			}

			s := NewY2BService(
				WithContext(t.Context()),
				WithCredential("", cwdFS),
				WithToken("", cwdFS),
			).(*svc)
			if s.credErr != nil {
				t.Fatalf("unexpected credErr: %v", s.credErr)
			}
			if s.oauthConfig == nil || s.oauthConfig.ClientID != tt.wantClientID {
				t.Errorf("oauthConfig = %+v, want ClientID %q", s.oauthConfig, tt.wantClientID)
			}
			if s.token == nil || s.token.AccessToken != tt.wantToken {
				t.Errorf("token = %+v, want %q", s.token, tt.wantToken)
			}
		})
	}

	t.Run("returns clear error when credential missing everywhere", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		s := NewY2BService(WithContext(t.Context()), WithCredential("", fstest.MapFS{})).(*svc)
		if s.credErr == nil || !strings.Contains(s.credErr.Error(), cfgDir) {
			t.Errorf("credErr = %v, want error mentioning %q", s.credErr, cfgDir)
		}
	})

	t.Run("encrypted credential with missing key reports decrypt error not not-found", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		keyring.MockInit()
		t.Cleanup(keyring.MockInit)

		credPath := filepath.Join(cfgDir, DefaultCredentialFile)
		if err := utils.WriteEncryptedFile(credPath, []byte(cfgCred), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile() error = %v", err)
		}
		if err := utils.DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}

		s := NewY2BService(WithContext(t.Context()), WithCredential("", fstest.MapFS{})).(*svc)
		if s.credErr == nil {
			t.Fatal("expected credErr when encryption key missing, got nil")
		}
		if strings.Contains(s.credErr.Error(), "not found in") {
			t.Errorf("credErr = %q, should report missing encryption key, not missing file", s.credErr.Error())
		}
	})
}
