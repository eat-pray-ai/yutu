// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"
	"gopkg.in/yaml.v3"
)

func testClientSecretJSON(clientID, clientSecret string) string {
	client := map[string]map[string]any{
		"installed": {
			"client_id":                   clientID,
			"client_secret":               clientSecret,
			"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
			"token_uri":                   "https://oauth2.googleapis.com/token",
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"redirect_uris":               []string{"http://localhost"},
		},
	}
	b, _ := json.Marshal(client)
	return string(b)
}

func setupIsolatedAuthEnv(t *testing.T) (cfgDir, workDir string) {
	t.Helper()
	xdg := t.TempDir()
	workDir = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CLIENT", "")
	t.Setenv("YUTU_TOKEN", "")
	t.Chdir(workDir)
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	return filepath.Join(xdg, "yutu"), workDir
}

func writeEncryptedAuthFiles(t *testing.T, cfgDir, clientJSON string, tokBytes []byte) (clientPath, tokPath string) {
	t.Helper()
	clientPath = filepath.Join(cfgDir, auth.DefaultClientFile)
	tokPath = filepath.Join(cfgDir, auth.DefaultTokenFile)
	if err := utils.WriteEncryptedFile(clientPath, []byte(clientJSON), 0o600); err != nil {
		t.Fatalf("WriteEncryptedFile(client) error = %v", err)
	}
	if err := utils.WriteEncryptedFile(tokPath, tokBytes, 0o600); err != nil {
		t.Fatalf("WriteEncryptedFile(token) error = %v", err)
	}
	return clientPath, tokPath
}

func runAuthCommand(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	root := &cobra.Command{Use: "yutu", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newAuthCmd())

	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{"auth"}, args...))

	_, err = root.ExecuteC()
	return outBuf.String(), errBuf.String(), err
}

func TestAuthCmd_RegistrationAndFlags(t *testing.T) {
	authCmd, _, err := cmd.RootCmd.Find([]string{"auth"})
	if err != nil || authCmd == nil || authCmd.Name() != "auth" {
		t.Fatalf("cmd.RootCmd.Find(auth) = (%v, %v), want auth command", authCmd, err)
	}

	assertFlag := func(c *cobra.Command, kind, name, shorthand, defVal string) {
		t.Helper()
		flags := c.Flags()
		switch kind {
		case "persistent":
			flags = c.PersistentFlags()
		case "inherited":
			flags = c.InheritedFlags()
		}
		f := flags.Lookup(name)
		if f == nil {
			t.Fatalf("%s missing %s flag --%s", c.CommandPath(), kind, name)
		}
		if f.Shorthand != shorthand {
			t.Errorf("%s --%s shorthand = %q, want %q", c.CommandPath(), name, f.Shorthand, shorthand)
		}
		if defVal != "" && f.DefValue != defVal {
			t.Errorf("%s --%s default = %q, want %q", c.CommandPath(), name, f.DefValue, defVal)
		}
	}

	if authCmd.LocalNonPersistentFlags().HasFlags() {
		t.Error("auth parent command should not define local non-persistent flags")
	}

	assertFlag(authCmd, "persistent", "client", "c", auth.DefaultClientFile)
	assertFlag(authCmd, "persistent", "token", "t", auth.DefaultTokenFile)

	var subNames []string
	for _, sub := range authCmd.Commands() {
		subNames = append(subNames, sub.Name())
		assertFlag(sub, "inherited", "client", "c", auth.DefaultClientFile)
		assertFlag(sub, "inherited", "token", "t", auth.DefaultTokenFile)
	}
	if want := []string{"login", "logout", "setup", "status"}; !slices.Equal(subNames, want) {
		t.Fatalf("auth subcommands = %v, want %v", subNames, want)
	}

	setupCmd, _, _ := authCmd.Find([]string{"setup"})
	assertFlag(setupCmd, "local", "project", "p", "")
	assertFlag(setupCmd, "local", "login", "l", "false")
	assertFlag(setupCmd, "local", "dry-run", "", "false")

	loginCmd, _, _ := authCmd.Find([]string{"login"})
	assertFlag(loginCmd, "local", "browser", "b", "true")
	assertFlag(loginCmd, "local", "scopes", "s", "[Youtube,ForceSsl,ChannelMembershipsCreator]")

	statusCmd, _, _ := authCmd.Find([]string{"status"})
	assertFlag(statusCmd, "local", "output", "o", "table")

	logoutCmd, _, _ := authCmd.Find([]string{"logout"})
	assertFlag(logoutCmd, "local", "yes", "y", "false")
}

func TestAuthLogin_Validation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "rejects invalid scope name",
			args:    []string{"login", "--scopes", "not-a-valid-scope"},
			wantErr: "unsupported scope",
		},
		{
			name:    "propagates missing client secret error",
			args:    []string{"login", "--browser=false"},
			wantErr: "read client secret",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupIsolatedAuthEnv(t)
			_, _, err := runAuthCommand(t, "", tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("auth %v error = %v, want substring %q", tt.args, err, tt.wantErr)
			}
		})
	}
}

func TestAuthStatus_Output(t *testing.T) {
	unwantedTableLabels := []string{
		"Valid", "Storage Backend", "Client Source", "Client Path",
		"Client Encrypted", "Token Source", "Token Path", "Token Encrypted",
	}

	t.Run("missing credentials", func(t *testing.T) {
		setupIsolatedAuthEnv(t)

		outTable, _, err := runAuthCommand(t, "", "status")
		if err != nil {
			t.Fatalf("status error = %v", err)
		}
		for _, want := range []string{"Status", "missing", "Client", "Token"} {
			if !strings.Contains(outTable, want) {
				t.Errorf("table output missing %q:\n%s", want, outTable)
			}
		}
		for _, unwanted := range unwantedTableLabels {
			if strings.Contains(outTable, unwanted) {
				t.Errorf("table output unexpectedly contained %q:\n%s", unwanted, outTable)
			}
		}
	})

	t.Run("encrypted config files across table, json, and yaml", func(t *testing.T) {
		cfgDir, _ := setupIsolatedAuthEnv(t)
		past := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
		tokBytes, _ := json.Marshal(map[string]any{
			"access_token": "expired-token",
			"token_type":   "Bearer",
			"expiry":       past.Format(time.RFC3339),
		})
		clientPath, tokPath := writeEncryptedAuthFiles(
			t, cfgDir, testClientSecretJSON("status-client-id", "status-secret"), tokBytes,
		)

		outTable, _, err := runAuthCommand(t, "", "status", "--output", "table")
		if err != nil {
			t.Fatalf("status --output table error = %v", err)
		}
		for _, want := range []string{
			"expired",
			clientPath + " (encrypted)",
			"status-client-id",
			tokPath + " (encrypted)",
			"2025-01-02T03:04:05Z",
		} {
			if !strings.Contains(outTable, want) {
				t.Errorf("table output missing %q:\n%s", want, outTable)
			}
		}
		for _, unwanted := range unwantedTableLabels {
			if strings.Contains(outTable, unwanted) {
				t.Errorf("table output unexpectedly contained %q:\n%s", unwanted, outTable)
			}
		}

		outJSON, _, err := runAuthCommand(t, "", "status", "-o", "json")
		if err != nil {
			t.Fatalf("status -o json error = %v", err)
		}
		var stJSON auth.Status
		if err := json.Unmarshal([]byte(outJSON), &stJSON); err != nil {
			t.Fatalf("json.Unmarshal error = %v\n%s", err, outJSON)
		}
		if stJSON.Client != clientPath || !stJSON.ClientEncrypted || stJSON.ClientID != "status-client-id" ||
			stJSON.Token != tokPath || !stJSON.TokenEncrypted || stJSON.Status != "expired" {
			t.Errorf("JSON status = %+v", stJSON)
		}

		outYAML, _, err := runAuthCommand(t, "", "status", "-o", "yaml")
		if err != nil {
			t.Fatalf("status -o yaml error = %v", err)
		}
		var stYAML auth.Status
		if err := yaml.Unmarshal([]byte(outYAML), &stYAML); err != nil {
			t.Fatalf("yaml.Unmarshal error = %v\n%s", err, outYAML)
		}
		if stYAML.Client != clientPath || stYAML.Token != tokPath ||
			stYAML.ClientID != "status-client-id" || stYAML.Status != "expired" {
			t.Errorf("YAML status = %+v", stYAML)
		}
	})

	t.Run("printAuthStatus includes scopes, errors, and rejects invalid output", func(t *testing.T) {
		expiry := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
		st := &auth.Status{
			Client:          "/tmp/client_secret.json",
			ClientEncrypted: true,
			ClientID:        "cid-123",
			ClientError:     "client warning",
			Token:           "/tmp/youtube.token.json",
			TokenEncrypted:  true,
			TokenError:      "tok warning",
			Status:          "valid",
			Expiry:          &expiry,
			Scopes:          []string{"Readonly"},
		}

		for _, format := range []string{"table", "json", "yaml"} {
			var buf bytes.Buffer
			if err := printAuthStatus(format, st, &buf); err != nil {
				t.Fatalf("printAuthStatus(%q) error = %v", format, err)
			}
			got := buf.String()
			for _, want := range []string{"cid-123", "Readonly", "client warning", "tok warning"} {
				if !strings.Contains(got, want) {
					t.Errorf("printAuthStatus(%q) missing %q:\n%s", format, want, got)
				}
			}
			if format == "table" {
				for _, want := range []string{"/tmp/client_secret.json (encrypted)", "/tmp/youtube.token.json (encrypted)"} {
					if !strings.Contains(got, want) {
						t.Errorf("table output missing %q:\n%s", want, got)
					}
				}
			}
		}

		var buf bytes.Buffer
		if err := printAuthStatus("xml", st, &buf); err == nil || !strings.Contains(err.Error(), "unsupported output format") {
			t.Fatalf("printAuthStatus(xml) error = %v, want unsupported output format", err)
		}
	})
}

func TestAuthLogout(t *testing.T) {
	t.Run("declining confirmation without --yes preserves files and keyring", func(t *testing.T) {
		cfgDir, _ := setupIsolatedAuthEnv(t)
		clientPath, tokPath := writeEncryptedAuthFiles(
			t, cfgDir, testClientSecretJSON("cid", "sec"), []byte(`{"token_type":"Bearer"}`),
		)

		_, stderr, err := runAuthCommand(t, "", "logout")
		if !errors.Is(err, utils.ErrNotConfirmed) {
			t.Fatalf("non-interactive logout error = %v, want ErrNotConfirmed", err)
		}
		if !strings.Contains(stderr, logoutConfirm) {
			t.Errorf("stderr = %q, want confirmation prompt", stderr)
		}

		origInteractive := utils.IsInteractive
		utils.IsInteractive = func(any) bool { return true }
		t.Cleanup(func() { utils.IsInteractive = origInteractive })

		if _, _, err = runAuthCommand(t, "n\n", "logout"); !errors.Is(err, utils.ErrNotConfirmed) {
			t.Fatalf("declined interactive logout error = %v, want ErrNotConfirmed", err)
		}

		for _, p := range []string{clientPath, tokPath} {
			if _, statErr := os.Stat(p); statErr != nil {
				t.Errorf("expected %q preserved, stat err = %v", p, statErr)
			}
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})

	t.Run("--yes deletes stored token while preserving client secret and key", func(t *testing.T) {
		cfgDir, _ := setupIsolatedAuthEnv(t)
		clientPath, tokPath := writeEncryptedAuthFiles(
			t, cfgDir, testClientSecretJSON("cid", "sec"), []byte(`{"token_type":"Bearer"}`),
		)

		stdout, _, err := runAuthCommand(t, "", "logout", "--yes")
		if err != nil {
			t.Fatalf("logout --yes error = %v", err)
		}
		if !strings.Contains(stdout, tokPath) {
			t.Errorf("logout stdout missing %q:\n%s", tokPath, stdout)
		}
		if _, statErr := os.Stat(tokPath); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("expected token file removed, stat err = %v", statErr)
		}
		if _, statErr := os.Stat(clientPath); statErr != nil {
			t.Errorf("expected encrypted client secret preserved, stat err = %v", statErr)
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})
}

func TestAuthCmd_BareHelpSkipsResolution(t *testing.T) {
	setupIsolatedAuthEnv(t)
	t.Setenv("YUTU_CLIENT", "env-custom-client.json")
	t.Setenv("YUTU_TOKEN", "env-custom-token.json")

	stdout, stderr, err := runAuthCommand(t, "")
	if err != nil {
		t.Fatalf("bare auth error = %v, stderr = %q", err, stderr)
	}
	for _, want := range []string{long, "login", "status", "logout", "--client", "--token"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("bare auth help output missing %q:\n%s", want, stdout)
		}
	}

	authCmd := newAuthCmd()
	if preErr := authCmd.PersistentPreRunE(authCmd, nil); preErr != nil {
		t.Fatalf("authCmd.PersistentPreRunE(authCmd) error = %v", preErr)
	}
	if got := authCmd.PersistentFlags().Lookup("client").Value.String(); got != auth.DefaultClientFile {
		t.Errorf("bare auth client flag = %q, want %q", got, auth.DefaultClientFile)
	}
	if got := authCmd.PersistentFlags().Lookup("token").Value.String(); got != auth.DefaultTokenFile {
		t.Errorf("bare auth token flag = %q, want %q", got, auth.DefaultTokenFile)
	}
}

func TestAuthCmd_PersistentFlagsResolveAcrossSubcommands(t *testing.T) {
	t.Run("status resolves -c and -t", func(t *testing.T) {
		_, cwd := setupIsolatedAuthEnv(t)
		relClient, relTok := "custom_client.json", "custom_tok.json"
		absClient, absTok := filepath.Join(cwd, relClient), filepath.Join(cwd, relTok)

		if err := os.WriteFile(absClient, []byte(testClientSecretJSON("custom-cid", "custom-sec")), 0o600); err != nil {
			t.Fatalf("WriteFile(client) error = %v", err)
		}
		tokBytes, _ := json.Marshal(map[string]any{
			"access_token": "custom-access-token",
			"token_type":   "Bearer",
			"expiry":       time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC).Format(time.RFC3339),
		})
		if err := os.WriteFile(absTok, tokBytes, 0o600); err != nil {
			t.Fatalf("WriteFile(token) error = %v", err)
		}

		outJSON, _, err := runAuthCommand(t, "", "status", "-c", relClient, "-t", relTok, "-o", "json")
		if err != nil {
			t.Fatalf("status -c -t error = %v", err)
		}
		var st auth.Status
		if err := json.Unmarshal([]byte(outJSON), &st); err != nil {
			t.Fatalf("json.Unmarshal error = %v\n%s", err, outJSON)
		}
		if st.Client != absClient || st.ClientID != "custom-cid" || st.Token != absTok {
			t.Errorf("status = %+v, want client=%q clientID=custom-cid tok=%q", st, absClient, absTok)
		}
	})

	t.Run("login resolves -c and -t", func(t *testing.T) {
		_, cwd := setupIsolatedAuthEnv(t)
		relClient, relTok := "login_client.json", "login_tok.json"
		absClient, absTok := filepath.Join(cwd, relClient), filepath.Join(cwd, relTok)

		if err := os.WriteFile(absClient, []byte("{not-valid-json"), 0o600); err != nil {
			t.Fatalf("WriteFile(client) error = %v", err)
		}

		_, _, err := runAuthCommand(t, "", "login", "-c", relClient, "-t", relTok, "--browser=false")
		if err == nil || !strings.Contains(err.Error(), "parse client secret") {
			t.Fatalf("login -c -t error = %v, want parse client secret", err)
		}

		authCmd := newAuthCmd()
		loginCmd, _, findErr := authCmd.Find([]string{"login"})
		if findErr != nil {
			t.Fatalf("Find(login) error = %v", findErr)
		}
		if err := loginCmd.ParseFlags([]string{"-c", relClient, "-t", relTok}); err != nil {
			t.Fatalf("ParseFlags error = %v", err)
		}
		if err := authCmd.PersistentPreRunE(loginCmd, nil); err != nil {
			t.Fatalf("PersistentPreRunE(login) error = %v", err)
		}
		if got := authCmd.PersistentFlags().Lookup("client").Value.String(); got != absClient {
			t.Errorf("resolved login client = %q, want %q", got, absClient)
		}
		if got := authCmd.PersistentFlags().Lookup("token").Value.String(); got != absTok {
			t.Errorf("resolved login token = %q, want %q", got, absTok)
		}
	})

	t.Run("logout resolves -c and -t", func(t *testing.T) {
		_, cwd := setupIsolatedAuthEnv(t)
		relClient, relTok := "logout_client.json", "logout_tok.json"
		absTok := filepath.Join(cwd, relTok)

		if err := os.WriteFile(absTok, []byte(`{"token_type":"Bearer"}`), 0o600); err != nil {
			t.Fatalf("WriteFile(token) error = %v", err)
		}

		stdout, _, err := runAuthCommand(t, "", "logout", "-c", relClient, "-t", relTok, "--yes")
		if err != nil {
			t.Fatalf("logout -c -t --yes error = %v", err)
		}
		if !strings.Contains(stdout, absTok) {
			t.Errorf("logout stdout missing resolved token path %q:\n%s", absTok, stdout)
		}
		if _, statErr := os.Stat(absTok); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("expected custom token file %q to be removed, stat err = %v", absTok, statErr)
		}
	})
}

func TestAuthSetup(t *testing.T) {
	t.Run("dry-run falls back cleanly when gcloud is not on PATH", func(t *testing.T) {
		cfgDir, _ := setupIsolatedAuthEnv(t)
		t.Setenv("PATH", t.TempDir())

		_, stderr, err := runAuthCommand(t, "", "setup", "--project", "demo-proj", "--dry-run")
		if err != nil {
			t.Fatalf("setup --dry-run error = %v", err)
		}
		wantClient := filepath.Join(cfgDir, auth.DefaultClientFile)
		for _, want := range []string{
			"DRY RUN",
			"gcloud CLI not found",
			"https://console.cloud.google.com/apis/credentials?project=demo-proj",
			wantClient,
		} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr missing %q:\n%s", want, stderr)
			}
		}
	})

	t.Run("interactive fallback saves encrypted client_secret.json", func(t *testing.T) {
		cfgDir, _ := setupIsolatedAuthEnv(t)
		t.Setenv("PATH", t.TempDir())

		origInteractive := utils.IsInteractive
		utils.IsInteractive = func(v any) bool {
			_, isReader := v.(*strings.Reader)
			return isReader
		}
		t.Cleanup(func() { utils.IsInteractive = origInteractive })

		stdin := "\ncmd-cid.apps.googleusercontent.com\ncmd-secret\n"
		stdout, _, err := runAuthCommand(t, stdin, "setup")
		if err != nil {
			t.Fatalf("interactive setup error = %v", err)
		}
		wantClient := filepath.Join(cfgDir, auth.DefaultClientFile)
		if !strings.Contains(stdout, wantClient) {
			t.Errorf("stdout missing %q:\n%s", wantClient, stdout)
		}
		raw, err := os.ReadFile(wantClient)
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", wantClient, err)
		}
		if !utils.IsEncrypted(raw) {
			t.Errorf("expected %q to be encrypted", wantClient)
		}
	})
}
