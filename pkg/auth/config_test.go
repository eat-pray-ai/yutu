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
	cfgClient := clientJSON("from-config-dir", "http://localhost", "https://oauth2.googleapis.com/token")
	cwdClient := clientJSON("from-cwd", "http://localhost", "https://oauth2.googleapis.com/token")
	envClient := clientJSON("from-env", "http://localhost", "https://oauth2.googleapis.com/token")
	cfgToken := `{"access_token":"token-from-config-dir"}`
	cwdToken := `{"access_token":"token-from-cwd"}`
	envToken := `{"access_token":"token-from-env"}`

	precedenceTests := []struct {
		name         string
		writeCfg     bool
		writeCwd     bool
		envClient    string
		envToken     string
		wantClientID string
		wantToken    string
	}{
		{
			name:         "reads from ConfigDir and ignores CWD",
			writeCfg:     true,
			writeCwd:     true,
			wantClientID: "from-config-dir",
			wantToken:    "token-from-config-dir",
		},
		{
			name:         "env vars override ConfigDir",
			writeCfg:     true,
			envClient:    envClient,
			envToken:     envToken,
			wantClientID: "from-env",
			wantToken:    "token-from-env",
		},
	}

	for _, tt := range precedenceTests {
		t.Run(tt.name, func(t *testing.T) {
			cfgDir := isolateAuthEnv(t)
			if tt.envClient != "" {
				t.Setenv("YUTU_CLIENT", tt.envClient)
			}
			if tt.envToken != "" {
				t.Setenv("YUTU_TOKEN", tt.envToken)
			}
			if tt.writeCfg {
				if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultClientFile), []byte(cfgClient), 0o600); err != nil {
					t.Fatalf("write config client: %v", err)
				}
				if err := utils.WriteFileAtomic(filepath.Join(cfgDir, DefaultTokenFile), []byte(cfgToken), 0o600); err != nil {
					t.Fatalf("write config token: %v", err)
				}
			}
			cwdFS := fstest.MapFS{}
			if tt.writeCwd {
				cwdFS[DefaultClientFile] = &fstest.MapFile{Data: []byte(cwdClient)}
				cwdFS[DefaultTokenFile] = &fstest.MapFile{Data: []byte(cwdToken)}
			}

			s := NewY2BService(
				WithContext(t.Context()),
				WithOAuthClient("", cwdFS),
				WithToken("", cwdFS),
			).(*svc)
			if s.clientErr != nil {
				t.Fatalf("unexpected clientErr: %v", s.clientErr)
			}
			if s.oauthConfig == nil || s.oauthConfig.ClientID != tt.wantClientID {
				t.Errorf("oauthConfig = %+v, want ClientID %q", s.oauthConfig, tt.wantClientID)
			}
			if s.token == nil || s.token.AccessToken != tt.wantToken {
				t.Errorf("token = %+v, want %q", s.token, tt.wantToken)
			}
		})
	}

	t.Run("ignores CWD files when ConfigDir is empty", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		cwdFS := fstest.MapFS{
			DefaultClientFile: &fstest.MapFile{Data: []byte(cwdClient)},
			DefaultTokenFile:  &fstest.MapFile{Data: []byte(cwdToken)},
		}
		s := NewY2BService(WithContext(t.Context()), WithOAuthClient("", cwdFS), WithToken("", cwdFS)).(*svc)
		if s.clientErr == nil || !strings.Contains(s.clientErr.Error(), cfgDir) {
			t.Errorf("clientErr = %v, want error mentioning %q", s.clientErr, cfgDir)
		}
		if s.token != nil {
			t.Errorf("token = %+v, want nil (CWD should not be auto-detected)", s.token)
		}
	})

	t.Run("encrypted client secret with missing key reports decrypt error not not-found", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		keyring.MockInit()
		t.Cleanup(keyring.MockInit)

		clientPath := filepath.Join(cfgDir, DefaultClientFile)
		if err := utils.WriteEncryptedFile(clientPath, []byte(cfgClient), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile() error = %v", err)
		}
		if err := utils.DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}

		s := NewY2BService(WithContext(t.Context()), WithOAuthClient("", fstest.MapFS{})).(*svc)
		if s.clientErr == nil {
			t.Fatal("expected clientErr when encryption key missing, got nil")
		}
		if strings.Contains(s.clientErr.Error(), "not found in") {
			t.Errorf("clientErr = %q, should report missing encryption key, not missing file", s.clientErr.Error())
		}
	})
}
