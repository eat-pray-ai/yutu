// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2/google"
)

func initSetupTestEnv(t *testing.T, withFakeGCloud bool) string {
	t.Helper()
	xdg := t.TempDir()
	binDir := t.TempDir()
	if withFakeGCloud {
		p := filepath.Join(binDir, "gcloud")
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatalf("WriteFile(fake gcloud) error = %v", err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("PATH", binDir)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	return filepath.Join(xdg, "yutu", DefaultClientFile)
}

func mockInteractiveStdin(t *testing.T) {
	t.Helper()
	orig := utils.IsInteractive
	utils.IsInteractive = func(v any) bool {
		_, isReader := v.(*strings.Reader)
		return isReader
	}
	t.Cleanup(func() { utils.IsInteractive = orig })
}

func TestSvc_Setup(t *testing.T) {
	t.Run("manual fallback non-interactive prints Console guide", func(t *testing.T) {
		clientPath := initSetupTestEnv(t, false)
		var out, errOut bytes.Buffer

		err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(clientPath, nil),
			WithProject("my-yt-proj"),
			WithIO(strings.NewReader(""), &out),
			WithErrOut(&errOut),
		).Setup()
		if err != nil {
			t.Fatalf("Setup() error = %v", err)
		}
		stderr := errOut.String()
		for _, want := range []string{
			"gcloud CLI not found",
			"https://console.cloud.google.com/apis/api/youtube.googleapis.com/overview?project=my-yt-proj",
			"https://console.cloud.google.com/auth/overview?project=my-yt-proj",
			"https://console.cloud.google.com/auth/audience?project=my-yt-proj",
			"https://console.cloud.google.com/auth/clients?project=my-yt-proj",
			"Test users",
			"Desktop app",
		} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr missing %q:\n%s", want, stderr)
			}
		}
	})

	t.Run("manual fallback interactive saves encrypted Client ID and Secret", func(t *testing.T) {
		clientPath := initSetupTestEnv(t, false)
		mockInteractiveStdin(t)
		var out, errOut bytes.Buffer

		stdin := "\n12345.apps.googleusercontent.com\nsuper-secret\n"
		err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(clientPath, nil),
			WithProject("manual-proj"),
			WithIO(strings.NewReader(stdin), &out),
			WithErrOut(&errOut),
		).Setup()
		if err != nil {
			t.Fatalf("Setup() error = %v", err)
		}

		raw, err := os.ReadFile(clientPath)
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		if !utils.IsEncrypted(raw) {
			t.Errorf("expected saved client_secret.json to be encrypted")
		}
		plain, err := utils.Decrypt(raw)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		cfg, err := google.ConfigFromJSON(plain, DefaultScopes...)
		if err != nil {
			t.Fatalf("ConfigFromJSON() error = %v", err)
		}
		if cfg.ClientID != "12345.apps.googleusercontent.com" || cfg.ClientSecret != "super-secret" {
			t.Errorf("parsed config = (%q, %q)", cfg.ClientID, cfg.ClientSecret)
		}
	})

	t.Run("gcloud interactive creates project, enables APIs, and imports JSON", func(t *testing.T) {
		clientPath := initSetupTestEnv(t, true)
		mockInteractiveStdin(t)

		downloadedPath := filepath.Join(t.TempDir(), "downloaded_client.json")
		downloadedJSON, err := buildDesktopClientJSON("imported-cid.apps.googleusercontent.com", "imported-sec", "yutu-new-proj")
		if err != nil {
			t.Fatalf("buildDesktopClientJSON() error = %v", err)
		}
		if err := os.WriteFile(downloadedPath, downloadedJSON, 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		var calls [][]string
		runCmd := func(args ...string) ([]byte, error) {
			calls = append(calls, slices.Clone(args))
			switch {
			case slices.Equal(args, []string{"config", "get-value", "account"}):
				return []byte("alice@example.com\n"), nil
			case slices.Equal(args, []string{"config", "get-value", "project"}):
				return []byte("(unset)\n"), nil
			case slices.Equal(args, []string{"projects", "create", "taken-proj"}):
				return []byte("ERROR: project ID already in use"), errors.New("exit 1")
			case slices.Equal(args, []string{"projects", "create", "yutu-new-proj"}):
				return []byte("Created."), nil
			case slices.Equal(args, []string{"config", "set", "project", "yutu-new-proj"}):
				return []byte("Updated."), nil
			case len(args) >= 2 && args[0] == "services" && args[1] == "enable":
				return []byte("Enabled."), nil
			default:
				t.Fatalf("unexpected gcloud args: %v", args)
				return nil, nil
			}
		}

		stdin := strings.Join([]string{
			"y",
			"taken-proj",
			"y",
			"yutu-new-proj",
			"y",
			"n",
			downloadedPath,
		}, "\n") + "\n"

		var out, errOut bytes.Buffer
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(clientPath, nil),
			WithIO(strings.NewReader(stdin), &out),
			WithErrOut(&errOut),
			withRunCmd(runCmd),
		).(*svc)
		if err := s.Setup(); err != nil {
			t.Fatalf("Setup() error = %v\nstderr:\n%s", err, errOut.String())
		}

		wantEnable := []string{"services", "enable", youtubeDataAPI, youtubeAnalyticsAPI, "--project", "yutu-new-proj"}
		if !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, wantEnable) }) {
			t.Errorf("gcloud calls = %v, want %v", calls, wantEnable)
		}
		if s.clientErr != nil {
			t.Errorf("clientErr = %v, want nil after saving client secret", s.clientErr)
		}
		if s.oauthConfig == nil || s.oauthConfig.ClientID != "imported-cid.apps.googleusercontent.com" {
			t.Errorf("saved oauthConfig = %+v", s.oauthConfig)
		}
	})

	t.Run("gcloud dry-run makes no mutating calls", func(t *testing.T) {
		clientPath := initSetupTestEnv(t, true)
		var calls [][]string
		runCmd := func(args ...string) ([]byte, error) {
			calls = append(calls, slices.Clone(args))
			if slices.Equal(args, []string{"config", "get-value", "account"}) {
				return []byte("alice@example.com\n"), nil
			}
			t.Fatalf("unexpected mutating gcloud call in dry-run: %v", args)
			return nil, nil
		}

		var out, errOut bytes.Buffer
		err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(clientPath, nil),
			WithProject("dry-proj"),
			WithDryRun(true),
			WithIO(strings.NewReader(""), &out),
			WithErrOut(&errOut),
			withRunCmd(runCmd),
		).Setup()
		if err != nil {
			t.Fatalf("Setup(dry-run) error = %v", err)
		}
		if len(calls) != 1 {
			t.Errorf("expected 1 read-only gcloud call, got %v", calls)
		}
	})

	t.Run("gcloud errors without active account or project", func(t *testing.T) {
		tests := []struct {
			name    string
			account string
			project string
			wantErr string
		}{
			{
				name:    "no active account",
				account: "(unset)",
				wantErr: "gcloud auth login",
			},
			{
				name:    "no configured project",
				account: "alice@example.com",
				project: "(unset)",
				wantErr: "--project",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				clientPath := initSetupTestEnv(t, true)
				runCmd := func(args ...string) ([]byte, error) {
					if slices.Equal(args, []string{"config", "get-value", "account"}) {
						return []byte(tt.account + "\n"), nil
					}
					if slices.Equal(args, []string{"config", "get-value", "project"}) {
						return []byte(tt.project + "\n"), nil
					}
					t.Fatalf("unexpected gcloud args: %v", args)
					return nil, nil
				}
				var out, errOut bytes.Buffer
				err := NewY2BService(
					WithContext(t.Context()),
					WithOAuthClient(clientPath, nil),
					WithIO(strings.NewReader(""), &out),
					WithErrOut(&errOut),
					withRunCmd(runCmd),
				).Setup()
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Setup() error = %v, want substring %q", err, tt.wantErr)
				}
			})
		}
	})

	t.Run("uses existing encrypted client_secret.json when confirmed", func(t *testing.T) {
		clientPath := initSetupTestEnv(t, false)
		mockInteractiveStdin(t)
		existing, _ := buildDesktopClientJSON("keep-me.apps.googleusercontent.com", "keep-sec", "keep-proj")
		if err := utils.WriteEncryptedFile(clientPath, existing, 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile() error = %v", err)
		}

		var out, errOut bytes.Buffer
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(clientPath, nil),
			WithProject("keep-proj"),
			WithIO(strings.NewReader("y\n"), &out),
			WithErrOut(&errOut),
		).(*svc)
		if err := s.Setup(); err != nil {
			t.Fatalf("Setup() error = %v", err)
		}
		if s.oauthConfig == nil || s.oauthConfig.ClientID != "keep-me.apps.googleusercontent.com" {
			t.Errorf("oauthConfig = %+v", s.oauthConfig)
		}
	})
}
