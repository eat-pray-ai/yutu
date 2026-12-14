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
	cred := map[string]map[string]any{
		"installed": {
			"client_id":                   clientID,
			"client_secret":               clientSecret,
			"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
			"token_uri":                   "https://oauth2.googleapis.com/token",
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"redirect_uris":               []string{"http://localhost"},
		},
	}
	b, _ := json.Marshal(cred)
	return string(b)
}

func setupIsolatedAuthEnv(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CREDENTIAL", "")
	t.Setenv("YUTU_TOKEN", "")
	t.Chdir(t.TempDir())
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	return filepath.Join(xdg, "yutu")
}

func runAuthCommand(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	root := &cobra.Command{Use: "yutu", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newAuthCmd())

	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	if stdin != "" {
		root.SetIn(strings.NewReader(stdin))
	} else {
		root.SetIn(bytes.NewReader(nil))
	}
	root.SetArgs(append([]string{"auth"}, args...))

	_, err = root.ExecuteC()
	return outBuf.String(), errBuf.String(), err
}

func TestAuthCmd_RegistrationAndFlags(t *testing.T) {
	authCmd, _, err := cmd.RootCmd.Find([]string{"auth"})
	if err != nil || authCmd == nil || authCmd.Name() != "auth" {
		t.Fatalf("cmd.RootCmd.Find(auth) = (%v, %v), want auth command", authCmd, err)
	}

	assertFlag := func(t *testing.T, c *cobra.Command, kind, name, shorthand, defVal string) {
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
		t.Errorf("auth parent command should not define local non-persistent flags")
	}

	assertFlag(t, authCmd, "persistent", "credential", "c", auth.DefaultCredentialFile)
	assertFlag(t, authCmd, "persistent", "token", "t", auth.DefaultTokenFile)

	expectedSubs := []string{"login", "status", "logout"}
	for _, name := range expectedSubs {
		sub, _, findErr := authCmd.Find([]string{name})
		if findErr != nil || sub == nil || sub.Name() != name {
			t.Fatalf("auth missing subcommand %q: (%v, %v)", name, sub, findErr)
		}
		assertFlag(t, sub, "inherited", "credential", "c", auth.DefaultCredentialFile)
		assertFlag(t, sub, "inherited", "token", "t", auth.DefaultTokenFile)
	}

	loginCmd, _, _ := authCmd.Find([]string{"login"})
	assertFlag(t, loginCmd, "local", "browser", "b", "true")
	assertFlag(t, loginCmd, "local", "scopes", "s", "[Youtube,ForceSsl,ChannelMembershipsCreator]")

	statusCmd, _, _ := authCmd.Find([]string{"status"})
	assertFlag(t, statusCmd, "local", "output", "o", "table")

	logoutCmd, _, _ := authCmd.Find([]string{"logout"})
	assertFlag(t, logoutCmd, "local", "yes", "y", "false")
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
			name:    "rejects full scope URL",
			args:    []string{"login", "--scopes", "https://www.googleapis.com/auth/youtube"},
			wantErr: "unsupported scope",
		},
		{
			name:    "rejects empty scopes",
			args:    []string{"login", "--scopes", ""},
			wantErr: "scopes cannot be empty",
		},
		{
			name:    "rejects whitespace-only scopes",
			args:    []string{"login", "--scopes", "   "},
			wantErr: "scopes cannot be empty",
		},
		{
			name:    "propagates missing client secret error",
			args:    []string{"login", "--browser=false"},
			wantErr: "failed to read client secret",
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
	t.Run("missing credentials in table, json, and yaml", func(t *testing.T) {
		setupIsolatedAuthEnv(t)

		outTable, _, err := runAuthCommand(t, "", "status")
		if err != nil {
			t.Fatalf("status error = %v", err)
		}
		for _, want := range []string{"Status", "missing", "Credential", "Token"} {
			if !strings.Contains(outTable, want) {
				t.Errorf("table output missing %q:\n%s", want, outTable)
			}
		}
		for _, unwanted := range []string{"Valid", "Storage Backend", "Credential Source", "Credential Path", "Credential Encrypted", "Token Source", "Token Path", "Token Encrypted"} {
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
			t.Fatalf("invalid JSON status output: %v\n%s", err, outJSON)
		}
		if stJSON.Status != "missing" || stJSON.Credential != "missing" || stJSON.Token != "missing" {
			t.Errorf("unexpected JSON status: %+v", stJSON)
		}

		outYAML, _, err := runAuthCommand(t, "", "status", "-o", "yaml")
		if err != nil {
			t.Fatalf("status -o yaml error = %v", err)
		}
		var stYAML auth.Status
		if err := yaml.Unmarshal([]byte(outYAML), &stYAML); err != nil {
			t.Fatalf("invalid YAML status output: %v\n%s", err, outYAML)
		}
		if stYAML.Status != "missing" || stYAML.Credential != "missing" || stYAML.Token != "missing" {
			t.Errorf("unexpected YAML status: %+v", stYAML)
		}
	})

	t.Run("encrypted config files with keyring backend", func(t *testing.T) {
		cfgDir := setupIsolatedAuthEnv(t)
		credPath := filepath.Join(cfgDir, auth.DefaultCredentialFile)
		tokPath := filepath.Join(cfgDir, auth.DefaultTokenFile)

		if err := utils.WriteEncryptedFile(credPath, []byte(testClientSecretJSON("status-client-id", "status-secret")), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(cred) error = %v", err)
		}
		past := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
		tokBytes, _ := json.Marshal(map[string]any{
			"access_token": "expired-token",
			"token_type":   "Bearer",
			"expiry":       past.Format(time.RFC3339),
		})
		if err := utils.WriteEncryptedFile(tokPath, tokBytes, 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(token) error = %v", err)
		}

		outTable, _, err := runAuthCommand(t, "", "status", "--output", "table")
		if err != nil {
			t.Fatalf("status --output table error = %v", err)
		}
		for _, want := range []string{
			"expired",
			credPath + " (encrypted)",
			"status-client-id",
			tokPath + " (encrypted)",
			"2025-01-02T03:04:05Z",
		} {
			if !strings.Contains(outTable, want) {
				t.Errorf("table output missing %q:\n%s", want, outTable)
			}
		}
		for _, unwanted := range []string{"Valid", "Storage Backend", "Credential Source", "Credential Path", "Credential Encrypted", "Token Source", "Token Path", "Token Encrypted"} {
			if strings.Contains(outTable, unwanted) {
				t.Errorf("table output unexpectedly contained %q:\n%s", unwanted, outTable)
			}
		}

		outJSON, _, err := runAuthCommand(t, "", "status", "--output", "json")
		if err != nil {
			t.Fatalf("status --output json error = %v", err)
		}
		var stJSON auth.Status
		if err := json.Unmarshal([]byte(outJSON), &stJSON); err != nil {
			t.Fatalf("json.Unmarshal error = %v\n%s", err, outJSON)
		}
		if stJSON.Credential != credPath || !stJSON.CredentialEncrypted || stJSON.ClientID != "status-client-id" {
			t.Errorf("JSON Credential = %+v", stJSON)
		}
		if stJSON.Token != tokPath || !stJSON.TokenEncrypted {
			t.Errorf("JSON Token = %+v", stJSON)
		}
		if stJSON.Status != "expired" {
			t.Errorf("JSON status = %+v", stJSON)
		}

		outYAML, _, err := runAuthCommand(t, "", "status", "--output", "yaml")
		if err != nil {
			t.Fatalf("status --output yaml error = %v", err)
		}
		var stYAML auth.Status
		if err := yaml.Unmarshal([]byte(outYAML), &stYAML); err != nil {
			t.Fatalf("yaml.Unmarshal error = %v\n%s", err, outYAML)
		}
		if stYAML.Credential != credPath || stYAML.Token != tokPath || stYAML.ClientID != "status-client-id" || stYAML.Status != "expired" {
			t.Errorf("YAML status = %+v", stYAML)
		}
	})

	t.Run("full status formatting includes scopes, errors, and rejects invalid output", func(t *testing.T) {
		expiry := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
		st := &auth.Status{
			Credential:          "/tmp/client_secret.json",
			CredentialEncrypted: true,
			ClientID:            "cid-123",
			CredentialError:     "cred warning",
			Token:               "/tmp/youtube.token.json",
			TokenEncrypted:      true,
			TokenError:          "tok warning",
			Status:              "valid",
			Expiry:              &expiry,
			Scopes:              []string{"Readonly"},
		}

		for _, format := range []string{"table", "json", "yaml"} {
			var buf bytes.Buffer
			if err := printAuthStatus(format, st, &buf); err != nil {
				t.Fatalf("printAuthStatus(%q) error = %v", format, err)
			}
			got := buf.String()
			for _, want := range []string{"cid-123", "Readonly", "cred warning", "tok warning"} {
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
		cfgDir := setupIsolatedAuthEnv(t)
		credPath := filepath.Join(cfgDir, auth.DefaultCredentialFile)
		tokPath := filepath.Join(cfgDir, auth.DefaultTokenFile)

		if err := utils.WriteEncryptedFile(credPath, []byte(testClientSecretJSON("cid", "sec")), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(cred) error = %v", err)
		}
		if err := utils.WriteEncryptedFile(tokPath, []byte(`{"token_type":"Bearer"}`), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(token) error = %v", err)
		}

		// Non-interactive stdin without --yes.
		_, stderr, err := runAuthCommand(t, "", "logout")
		if !errors.Is(err, utils.ErrNotConfirmed) {
			t.Fatalf("non-interactive logout error = %v, want ErrNotConfirmed", err)
		}
		if !strings.Contains(stderr, logoutConfirm) {
			t.Errorf("stderr = %q, want confirmation prompt", stderr)
		}

		// Interactive stdin answering "n".
		origInteractive := utils.IsInteractive
		utils.IsInteractive = func(any) bool { return true }
		t.Cleanup(func() { utils.IsInteractive = origInteractive })

		_, _, err = runAuthCommand(t, "n\n", "logout")
		if !errors.Is(err, utils.ErrNotConfirmed) {
			t.Fatalf("declined interactive logout error = %v, want ErrNotConfirmed", err)
		}

		if _, statErr := os.Stat(credPath); statErr != nil {
			t.Errorf("expected credential file preserved, stat err = %v", statErr)
		}
		if _, statErr := os.Stat(tokPath); statErr != nil {
			t.Errorf("expected token file preserved, stat err = %v", statErr)
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})

	t.Run("--yes deletes stored token while preserving client secret and encryption key", func(t *testing.T) {
		cfgDir := setupIsolatedAuthEnv(t)
		credPath := filepath.Join(cfgDir, auth.DefaultCredentialFile)
		tokPath := filepath.Join(cfgDir, auth.DefaultTokenFile)

		if err := utils.WriteEncryptedFile(credPath, []byte(testClientSecretJSON("cid", "sec")), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(cred) error = %v", err)
		}
		if err := utils.WriteEncryptedFile(tokPath, []byte(`{"token_type":"Bearer"}`), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(token) error = %v", err)
		}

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
		if _, statErr := os.Stat(credPath); statErr != nil {
			t.Errorf("expected encrypted credential preserved, stat err = %v", statErr)
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})
}

func TestAuthSubcommands_ExistInCoreList(t *testing.T) {
	authCmd, _, err := cmd.RootCmd.Find([]string{"auth"})
	if err != nil {
		t.Fatalf("cmd.RootCmd.Find(auth) error = %v", err)
	}
	var names []string
	for _, sub := range authCmd.Commands() {
		names = append(names, sub.Name())
	}
	for _, want := range []string{"login", "status", "logout"} {
		if !slices.Contains(names, want) {
			t.Errorf("auth subcommands = %v, missing %q", names, want)
		}
	}
	if slices.Contains(names, "export") {
		t.Errorf("auth subcommands = %v, export should not exist", names)
	}
}

func TestAuthCmd_BareHelpSkipsResolution(t *testing.T) {
	setupIsolatedAuthEnv(t)
	t.Setenv("YUTU_CREDENTIAL", "env-custom-cred.json")
	t.Setenv("YUTU_TOKEN", "env-custom-token.json")

	stdout, stderr, err := runAuthCommand(t, "")
	if err != nil {
		t.Fatalf("bare auth error = %v, stderr = %q", err, stderr)
	}
	for _, want := range []string{long, "login", "status", "logout", "--credential", "--token"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("bare auth help output missing %q:\n%s", want, stdout)
		}
	}

	authCmd := newAuthCmd()
	if preErr := authCmd.PersistentPreRunE(authCmd, nil); preErr != nil {
		t.Fatalf("authCmd.PersistentPreRunE(authCmd) error = %v", preErr)
	}
	if got := authCmd.PersistentFlags().Lookup("credential").Value.String(); got != auth.DefaultCredentialFile {
		t.Errorf("bare auth credential flag mutated to %q, want %q", got, auth.DefaultCredentialFile)
	}
	if got := authCmd.PersistentFlags().Lookup("token").Value.String(); got != auth.DefaultTokenFile {
		t.Errorf("bare auth token flag mutated to %q, want %q", got, auth.DefaultTokenFile)
	}
}

func TestAuthCmd_PersistentFlagsResolveAcrossSubcommands(t *testing.T) {
	t.Run("status resolves -c and -t", func(t *testing.T) {
		setupIsolatedAuthEnv(t)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("os.Getwd() error = %v", err)
		}
		relCred := "custom_cred.json"
		relTok := "custom_tok.json"
		absCred := filepath.Join(cwd, relCred)
		absTok := filepath.Join(cwd, relTok)

		if err := os.WriteFile(absCred, []byte(testClientSecretJSON("custom-cid", "custom-sec")), 0o600); err != nil {
			t.Fatalf("WriteFile(cred) error = %v", err)
		}
		tokBytes, _ := json.Marshal(map[string]any{
			"access_token": "custom-access-token",
			"token_type":   "Bearer",
			"expiry":       time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC).Format(time.RFC3339),
		})
		if err := os.WriteFile(absTok, tokBytes, 0o600); err != nil {
			t.Fatalf("WriteFile(token) error = %v", err)
		}

		outJSON, _, err := runAuthCommand(t, "", "status", "-c", relCred, "-t", relTok, "-o", "json")
		if err != nil {
			t.Fatalf("status -c -t error = %v", err)
		}
		var st auth.Status
		if err := json.Unmarshal([]byte(outJSON), &st); err != nil {
			t.Fatalf("json.Unmarshal error = %v\n%s", err, outJSON)
		}
		if st.Credential != absCred || st.ClientID != "custom-cid" {
			t.Errorf("status credential = %+v, want path %q and clientID custom-cid", st, absCred)
		}
		if st.Token != absTok {
			t.Errorf("status token = %+v, want path %q", st, absTok)
		}
	})

	t.Run("login resolves -c and -t", func(t *testing.T) {
		setupIsolatedAuthEnv(t)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("os.Getwd() error = %v", err)
		}
		relCred := "login_cred.json"
		relTok := "login_tok.json"
		absCred := filepath.Join(cwd, relCred)
		absTok := filepath.Join(cwd, relTok)

		if err := os.WriteFile(absCred, []byte("{not-valid-json"), 0o600); err != nil {
			t.Fatalf("WriteFile(cred) error = %v", err)
		}

		_, _, err = runAuthCommand(t, "", "login", "-c", relCred, "-t", relTok, "--browser=false")
		if err == nil || !strings.Contains(err.Error(), "failed to parse client secret") {
			t.Fatalf("login -c -t error = %v, want failed to parse client secret", err)
		}

		// Also verify PersistentPreRunE resolves both -c and -t on loginCmd.
		authCmd := newAuthCmd()
		loginCmd, _, findErr := authCmd.Find([]string{"login"})
		if findErr != nil {
			t.Fatalf("Find(login) error = %v", findErr)
		}
		if err := loginCmd.ParseFlags([]string{"-c", relCred, "-t", relTok}); err != nil {
			t.Fatalf("ParseFlags error = %v", err)
		}
		if err := authCmd.PersistentPreRunE(loginCmd, nil); err != nil {
			t.Fatalf("PersistentPreRunE(login) error = %v", err)
		}
		if got := authCmd.PersistentFlags().Lookup("credential").Value.String(); got != absCred {
			t.Errorf("resolved login credential = %q, want %q", got, absCred)
		}
		if got := authCmd.PersistentFlags().Lookup("token").Value.String(); got != absTok {
			t.Errorf("resolved login token = %q, want %q", got, absTok)
		}
	})

	t.Run("logout resolves -c and -t", func(t *testing.T) {
		setupIsolatedAuthEnv(t)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("os.Getwd() error = %v", err)
		}
		relCred := "logout_cred.json"
		relTok := "logout_tok.json"
		absTok := filepath.Join(cwd, relTok)

		if err := os.WriteFile(absTok, []byte(`{"token_type":"Bearer"}`), 0o600); err != nil {
			t.Fatalf("WriteFile(token) error = %v", err)
		}

		stdout, _, err := runAuthCommand(t, "", "logout", "-c", relCred, "-t", relTok, "--yes")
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
