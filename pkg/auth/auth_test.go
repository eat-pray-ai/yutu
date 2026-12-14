// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"golang.org/x/oauth2"
	"google.golang.org/api/youtube/v3"
)

func validCredentialJSON(redirectURL string) string {
	return validCredentialJSONWithTokenURL(redirectURL, "https://oauth2.googleapis.com/token")
}

func validCredentialJSONWithTokenURL(redirectURL string, tokenURL string) string {
	cred := map[string]map[string]any{
		"installed": {
			"client_id":                   "test-client-id",
			"project_id":                  "test-project",
			"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
			"token_uri":                   tokenURL,
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"client_secret":               "test-secret",
			"redirect_uris":               []string{redirectURL},
		},
	}
	b, _ := json.Marshal(cred)
	return string(b)
}

func ephemeralAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen on random port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func newTestHTTPServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewTestServer(t, handler)
	ts.Start()
	return ts
}

func TestWithCredential_OAuthConfig(t *testing.T) {
	expectedScopes := []string{
		youtube.YoutubeScope,
		youtube.YoutubeForceSslScope,
		youtube.YoutubeChannelMembershipsCreatorScope,
	}

	tests := []struct {
		name            string
		opts            []Option
		wantRedirectURL string
		wantErr         bool
	}{
		{
			name: "default redirect URL when credential omits port",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
			},
			wantRedirectURL: DefaultRedirectURL,
		},
		{
			name: "preserves explicit port from credential",
			opts: []Option{
				WithCredential(validCredentialJSON("http://127.0.0.1:9000"), os.DirFS(".")),
			},
			wantRedirectURL: "http://127.0.0.1:9000",
		},
		{
			name: "invalid JSON",
			opts: []Option{
				WithCredential("not-a-json", os.DirFS(".")),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewY2BService(tt.opts...).(*svc)
			if tt.wantErr {
				if s.credErr == nil || s.credErr.Error() == "" {
					t.Fatalf("credErr = %v, want non-empty error", s.credErr)
				}
				return
			}
			if s.credErr != nil {
				t.Fatalf("credErr = %v", s.credErr)
			}
			if s.oauthConfig == nil {
				t.Fatal("oauthConfig = nil, want non-nil")
			}
			if s.oauthConfig.ClientID != "test-client-id" {
				t.Errorf("ClientID = %q, want %q", s.oauthConfig.ClientID, "test-client-id")
			}
			if s.oauthConfig.ClientSecret != "test-secret" {
				t.Errorf("ClientSecret = %q, want %q", s.oauthConfig.ClientSecret, "test-secret")
			}
			if s.oauthConfig.RedirectURL != tt.wantRedirectURL {
				t.Errorf("RedirectURL = %q, want %q", s.oauthConfig.RedirectURL, tt.wantRedirectURL)
			}
			if !slices.Equal(s.oauthConfig.Scopes, expectedScopes) {
				t.Errorf("Scopes = %v, want %v", s.oauthConfig.Scopes, expectedScopes)
			}
		})
	}
}

func TestSvc_GetService(t *testing.T) {
	expiry := time.Now().Add(time.Hour).Format(time.RFC3339)

	t.Run("init error", func(t *testing.T) {
		s := NewY2BService(WithCredential("not-a-json", os.DirFS("."))).(*svc)
		if _, err := s.GetService(); err == nil {
			t.Fatal("expected init error, got nil")
		}
	})

	t.Run("valid cached token", func(t *testing.T) {
		s := NewY2BService(
			WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
			WithToken(
				`{"access_token":"cached-token","token_type":"Bearer","expiry":"`+expiry+`"}`,
				os.DirFS("."),
			),
		).(*svc)

		service, err := s.GetService()
		if err != nil {
			t.Fatalf("GetService() error = %v", err)
		}
		if service == nil {
			t.Fatal("GetService() returned nil service")
		}
	})

	directTokenTests := []struct {
		name      string
		envVal    string
		wantToken string
	}{
		{
			name:      "direct raw access token without credential",
			envVal:    "ya29.pre-obtained-access-token",
			wantToken: "ya29.pre-obtained-access-token",
		},
		{
			name:      "direct valid JSON token without credential",
			envVal:    `{"access_token":"cached-json-token","token_type":"Bearer","expiry":"` + expiry + `"}`,
			wantToken: "cached-json-token",
		},
	}

	for _, tt := range directTokenTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("YUTU_TOKEN", tt.envVal)

			var gotAuth string
			srv := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[]}`)
			})

			s := NewY2BService(
				WithContext(t.Context()),
				WithCredential("invalid-or-missing-credential", os.DirFS(".")),
				WithToken("", os.DirFS(".")),
			)

			service, err := s.GetService()
			if err != nil {
				t.Fatalf("GetService() error = %v", err)
			}
			service.BasePath = srv.URL

			if _, err := service.Channels.List([]string{"id"}).Mine(true).Do(); err != nil {
				t.Fatalf("Channels.List() error = %v", err)
			}
			if want := "Bearer " + tt.wantToken; gotAuth != want {
				t.Errorf("Authorization header = %q, want %q", gotAuth, want)
			}
		})
	}
}

func TestSvc_RefreshClient(t *testing.T) {
	tests := []struct {
		name        string
		opts        []Option
		wantErr     error
		wantWrapped bool
	}{
		{
			name: "non-interactive missing token returns ErrAuthRequired",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithInteractive(false),
			},
			wantErr: ErrAuthRequired,
		},
		{
			name: "non-interactive malformed token wraps underlying error",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithToken("{bad-json", os.DirFS(".")),
				WithInteractive(false),
			},
			wantErr:     ErrAuthRequired,
			wantWrapped: true,
		},
		{
			name: "non-interactive expired unrefreshable token returns ErrAuthRequired",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithToken(
					`{"access_token":"expired","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
					os.DirFS("."),
				),
				WithInteractive(false),
			},
			wantErr: ErrAuthRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewY2BService(tt.opts...).(*svc)

			_, err := s.refreshClient()
			if err == nil {
				t.Fatal("refreshClient() error = nil, want error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("refreshClient() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantWrapped && err == tt.wantErr {
				t.Fatal("refreshClient() hid underlying error")
			}
		})
	}

	t.Run("interactive expired unrefreshable token falls back to OAuth and saves", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"reauthed-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithContext(t.Context()),
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithToken(
				`{"access_token":"expired","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
				os.DirFS("."),
			),
			WithBrowser(false),
			WithIO(nil, nil),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=reauth-state&code=reauth-code", nil
			}),
		).(*svc)
		s.state = "reauth-state"

		client, err := s.refreshClient()
		if err != nil {
			t.Fatalf("refreshClient() error = %v, want nil", err)
		}
		if client == nil {
			t.Fatal("refreshClient() returned nil client")
		}
		if s.token == nil || s.token.AccessToken != "reauthed-token" {
			t.Errorf("s.token = %+v, want AccessToken reauthed-token", s.token)
		}
	})

	t.Run("refresh succeeds even when saving token fails", func(t *testing.T) {
		xdg := t.TempDir()
		if err := os.Chmod(xdg, 0o555); err != nil {
			t.Fatalf("chmod temp dir: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(xdg, 0o755) })
		t.Setenv("XDG_CONFIG_HOME", xdg)

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"refreshed-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithContext(t.Context()),
			WithCredential(validCredentialJSONWithTokenURL("http://localhost", tokenServer.URL), os.DirFS(".")),
			WithToken(
				`{"access_token":"expired","refresh_token":"refresh-xyz","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
				os.DirFS("."),
			),
			WithInteractive(false),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil {
			t.Fatalf("refreshClient() error = %v, want nil", err)
		}
		if client == nil {
			t.Fatal("refreshClient() returned nil client")
		}
		if s.token == nil || s.token.AccessToken != "refreshed-token" {
			t.Errorf("s.token = %+v, want AccessToken refreshed-token", s.token)
		}
	})

	t.Run("valid token returns static client even if credential OAuth config fails", func(t *testing.T) {
		expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
		s := NewY2BService(
			WithContext(t.Context()),
			WithCredential(`{"not_oauth":"json"}`, os.DirFS(".")),
			WithToken(
				`{"access_token":"still-valid","token_type":"Bearer","expiry":"`+expiry+`"}`,
				os.DirFS("."),
			),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil {
			t.Fatalf("refreshClient() error = %v, want nil", err)
		}
		if client == nil {
			t.Fatal("refreshClient() returned nil client")
		}
	})

	t.Run("refresh updates s.token and saves to ConfigDir", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"saved-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithContext(t.Context()),
			WithCredential(validCredentialJSONWithTokenURL("http://localhost", tokenServer.URL), os.DirFS(".")),
			WithToken(
				`{"access_token":"expired","refresh_token":"refresh-xyz","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
				os.DirFS("."),
			),
			WithInteractive(false),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil {
			t.Fatalf("refreshClient() error = %v, want nil", err)
		}
		if client == nil {
			t.Fatal("refreshClient() returned nil client")
		}
		if s.token == nil || s.token.AccessToken != "saved-token" {
			t.Errorf("s.token = %+v, want AccessToken saved-token", s.token)
		}

		raw, err := os.ReadFile(filepath.Join(xdg, "yutu", DefaultTokenFile))
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		plain, err := utils.Decrypt(raw)
		if err != nil {
			t.Fatalf("Decrypt() error = %v", err)
		}
		if !strings.Contains(string(plain), "saved-token") {
			t.Errorf("saved file = %q, want to contain saved-token", plain)
		}
	})
}

func TestWithCredential(t *testing.T) {
	credential := validCredentialJSON("http://localhost")

	tests := []struct {
		name   string
		envVal string
		input  string
		want   string
	}{
		{
			name:   "from env",
			envVal: credential,
			input:  "",
			want:   credential,
		},
		{
			name:  "base64",
			input: base64.StdEncoding.EncodeToString([]byte(credential)),
			want:  credential,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envVal != "" {
				t.Setenv("YUTU_CREDENTIAL", tt.envVal)
			}
			s := NewY2BService(WithCredential(tt.input, os.DirFS("."))).(*svc)
			if string(s.credData) != tt.want {
				t.Errorf("credData = %q, want %q", s.credData, tt.want)
			}
			if s.oauthConfig == nil || s.oauthConfig.ClientID != "test-client-id" {
				t.Errorf("oauthConfig = %+v, want ClientID test-client-id", s.oauthConfig)
			}
			if s.credErr != nil {
				t.Errorf("credErr = %v, want nil", s.credErr)
			}
		})
	}
}

func TestWithToken(t *testing.T) {
	tests := []struct {
		name   string
		envVal string
		input  string
		want   string
	}{
		{
			name:   "from env",
			envVal: `{"access_token":"env-token"}`,
			input:  "",
			want:   "env-token",
		},
		{
			name:  "base64",
			input: base64.StdEncoding.EncodeToString([]byte(`{"access_token":"b64-token"}`)),
			want:  "b64-token",
		},
		{
			name:  "json",
			input: `{"access_token":"json-token"}`,
			want:  "json-token",
		},
		{
			name:  "raw access token",
			input: "ya29.pre-obtained-access-token",
			want:  "ya29.pre-obtained-access-token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envVal != "" {
				t.Setenv("YUTU_TOKEN", tt.envVal)
			}
			s := NewY2BService(WithToken(tt.input, os.DirFS("."))).(*svc)
			if s.token == nil || s.token.AccessToken != tt.want {
				t.Errorf("token = %+v, want AccessToken %q", s.token, tt.want)
			}
		})
	}
}

func TestSvc_StartWebServer(t *testing.T) {
	t.Run("invalid URL", func(t *testing.T) {
		s := NewY2BService().(*svc)
		s.state = "state"

		_, _, err := s.startWebServer("://bad-url")
		if err == nil || err.Error() == "" {
			t.Fatalf("startWebServer() error = %v, want non-empty error", err)
		}
	})

	t.Run("port conflict", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to listen on random port: %v", err)
		}
		t.Cleanup(func() { _ = ln.Close() })

		s := NewY2BService().(*svc)
		s.state = "state"

		if _, _, err = s.startWebServer(fmt.Sprintf("http://%s", ln.Addr().String())); err == nil {
			t.Fatal("expected error due to port conflict, got nil")
		}
	})

	t.Run("state mismatch", func(t *testing.T) {
		redirectURL := fmt.Sprintf("http://%s", ephemeralAddr(t))

		s := NewY2BService().(*svc)
		s.state = "expected-state"
		codeCh, closeServer, err := s.startWebServer(redirectURL)
		if err != nil {
			t.Fatalf("startWebServer() error = %v", err)
		}
		t.Cleanup(func() { _ = closeServer() })

		resp, err := http.Get(redirectURL + "/?state=wrong&code=code123")
		if err != nil {
			t.Fatalf("failed to send HTTP request: %v", err)
		}
		_ = resp.Body.Close()

		select {
		case <-codeCh:
			t.Fatal("expected no code to be sent on state mismatch")
		case <-time.After(100 * time.Millisecond):
		}
	})

	t.Run("success", func(t *testing.T) {
		redirectURL := fmt.Sprintf("http://%s", ephemeralAddr(t))

		s := NewY2BService().(*svc)
		s.state = "test-state"
		codeCh, closeServer, err := s.startWebServer(redirectURL)
		if err != nil {
			t.Fatalf("startWebServer() error = %v", err)
		}
		t.Cleanup(func() { _ = closeServer() })

		go func() {
			resp, reqErr := http.Get(redirectURL + "/?state=test-state&code=auth-code-123")
			if reqErr == nil {
				_ = resp.Body.Close()
			}
		}()

		select {
		case code := <-codeCh:
			if code != "auth-code-123" {
				t.Errorf("code = %q, want %q", code, "auth-code-123")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for code")
		}
	})
}

func TestSvc_GetCodeFromPrompt(t *testing.T) {
	tests := []struct {
		name           string
		in             io.Reader
		state          string
		wantCode       string
		wantOutContain []string
		wantErrContain string
	}{
		{
			name:     "success",
			in:       strings.NewReader("http://localhost:8216/?state=test-state&code=some-code\n"),
			state:    "test-state",
			wantCode: "some-code",
			wantOutContain: []string{
				openBrowserHint[:20],
				"Paste the full redirect URL",
				"http://localhost:8216/?state=...&code=...",
			},
		},
		{
			name:     "url decode",
			in:       strings.NewReader("http://localhost:8216/?state=test-state&code=4%2Fabc\n"),
			state:    "test-state",
			wantCode: "4/abc",
		},
		{
			name:           "read error",
			in:             iotest.ErrReader(fmt.Errorf("read error")),
			wantErrContain: "failed to read prompt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			s := NewY2BService(WithIO(tt.in, &out)).(*svc)
			s.state = tt.state

			code, err := s.getCodeFromPrompt(
				"http://example.com/auth", "http://localhost:8216",
			)
			if tt.wantErrContain != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Fatalf("getCodeFromPrompt() error = %v, want substring %q", err, tt.wantErrContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("getCodeFromPrompt() error = %v", err)
			}
			if code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}
			outStr := out.String()
			for _, sub := range tt.wantOutContain {
				if !strings.Contains(outStr, sub) {
					t.Errorf("output = %q, want substring %q", outStr, sub)
				}
			}
		})
	}
}

func TestSaveEncryptedFile(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)

		if err := saveEncryptedFile([]byte(`{"access_token":"test-token"}`), DefaultTokenFile, saveTokenFailed); err != nil {
			t.Fatalf("saveEncryptedFile() error = %v", err)
		}

		data, err := os.ReadFile(filepath.Join(xdg, "yutu", DefaultTokenFile))
		if err != nil {
			t.Fatalf("failed to read saved token file: %v", err)
		}
		if !utils.IsEncrypted(data) {
			t.Fatal("expected saved token file to be encrypted")
		}
		plain, err := utils.Decrypt(data)
		if err != nil {
			t.Fatalf("failed to decrypt saved token: %v", err)
		}
		var savedToken oauth2.Token
		if err := json.Unmarshal(plain, &savedToken); err != nil {
			t.Fatalf("failed to unmarshal saved token: %v", err)
		}
		if savedToken.AccessToken != "test-token" {
			t.Errorf("AccessToken = %q, want %q", savedToken.AccessToken, "test-token")
		}
	})

	t.Run("invalid path", func(t *testing.T) {
		xdg := t.TempDir()
		if err := os.Chmod(xdg, 0o555); err != nil {
			t.Fatalf("failed to chmod temp dir: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(xdg, 0o755) })
		t.Setenv("XDG_CONFIG_HOME", xdg)

		if err := saveEncryptedFile([]byte(`{"access_token":"abc"}`), DefaultTokenFile, saveTokenFailed); err == nil {
			t.Fatal("expected error from saveEncryptedFile with read-only dir, got nil")
		}
	})
}

func TestSvc_WaitForCode(t *testing.T) {
	t.Run("context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		s := NewY2BService(
			WithContext(ctx),
			WithCallbackTimeout(time.Hour),
		).(*svc)

		_, err := s.waitForCode(make(chan string))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForCode() error = %v, want context.Canceled", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s := NewY2BService(WithCallbackTimeout(2 * time.Minute)).(*svc)

			_, err := s.waitForCode(make(chan string))
			if err == nil || !strings.Contains(err.Error(), "authorization timed out after 2m0s") {
				t.Fatalf(
					"waitForCode() error = %v, want authorization timed out after 2m0s", err,
				)
			}
		})
	})
}

func TestParseAuthInput(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		expectedState string
		want          string
		wantErr       string
	}{
		{
			name:          "full redirect URL with matching state",
			raw:           "http://localhost:8216/?state=expected-state&code=4%2F0Abc&scope=https://www.googleapis.com/auth/youtube",
			expectedState: "expected-state",
			want:          "4/0Abc",
		},
		{
			name:          "full redirect URL with mismatched state",
			raw:           "http://localhost:8216/?state=wrong-state&code=4%2F0Abc",
			expectedState: "expected-state",
			wantErr:       stateMatchFailed,
		},
		{
			name:          "full redirect URL missing state",
			raw:           "http://localhost:8216/?code=4%2F0Abc",
			expectedState: "expected-state",
			wantErr:       stateMatchFailed,
		},
		{
			name:          "full redirect URL missing code",
			raw:           "http://localhost:8216/?state=expected-state",
			expectedState: "expected-state",
			wantErr:       "missing code parameter",
		},
		{
			name:          "non-URL rejected",
			raw:           "raw-code-only",
			expectedState: "st",
			wantErr:       "expected full redirect URL",
		},
		{
			name:          "empty input",
			raw:           "   ",
			expectedState: "st",
			wantErr:       readPromptFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAuthInput(tt.raw, tt.expectedState)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseAuthInput() error = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAuthInput() unexpected error = %v", err)
			}
			if got != tt.want {
				t.Errorf("parseAuthInput() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSvc_GetTokenFromWeb(t *testing.T) {
	t.Run("prompt fallback success", func(t *testing.T) {
		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"web-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithIO(strings.NewReader("http://localhost:8216/?state=test-state&code=manual-code\n"), io.Discard),
		).(*svc)
		s.state = "test-state"
		s.openURLFunc = func(string) error { return errors.New("browser unavailable") }

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if token.AccessToken != "web-token" {
			t.Errorf("AccessToken = %q, want web-token", token.AccessToken)
		}
	})

	t.Run("exchange error", func(t *testing.T) {
		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "bad token", http.StatusBadRequest)
		})

		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithIO(strings.NewReader("http://localhost:8216/?state=test-state&code=manual-code\n"), io.Discard),
		).(*svc)
		s.state = "test-state"
		s.openURLFunc = func(string) error { return errors.New("browser unavailable") }

		_, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err == nil || !strings.Contains(err.Error(), exchangeFailed) {
			t.Fatalf("getTokenFromWeb() error = %v, want %q", err, exchangeFailed)
		}
	})

	t.Run("no browser with full redirect URL", func(t *testing.T) {
		var receivedCode string
		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			receivedCode = r.FormValue("code")
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"remote-token","token_type":"Bearer","expires_in":3600}`)
		})

		browserOpened := false
		var observedAuthURL string
		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithBrowser(false),
			WithOpenURL(func(string) error {
				browserOpened = true
				return nil
			}),
			WithOnAuthURL(func(u string) {
				observedAuthURL = u
			}),
		).(*svc)
		s.state = "remote-state"
		s.in = strings.NewReader("http://localhost:8216/?state=remote-state&code=4%2Fremote-code&scope=test\n")
		s.out = io.Discard

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if browserOpened {
			t.Error("expected openURL not to be called when WithBrowser(false)")
		}
		if observedAuthURL != "http://example.com/auth" {
			t.Errorf("observedAuthURL = %q, want %q", observedAuthURL, "http://example.com/auth")
		}
		if receivedCode != "4/remote-code" {
			t.Errorf("exchanged code = %q, want %q", receivedCode, "4/remote-code")
		}
		if token.AccessToken != "remote-token" {
			t.Errorf("AccessToken = %q, want remote-token", token.AccessToken)
		}
	})

	t.Run("remote SSH auto no browser", func(t *testing.T) {
		t.Setenv("SSH_CONNECTION", "10.0.0.1 12345 10.0.0.2 22")

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"ssh-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithIO(strings.NewReader("http://localhost:8216/?state=ssh-state&code=ssh-code\n"), io.Discard),
		).(*svc)
		s.state = "ssh-state"

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if token.AccessToken != "ssh-token" {
			t.Errorf("AccessToken = %q, want ssh-token", token.AccessToken)
		}
	})

	t.Run("code provider", func(t *testing.T) {
		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"gui-token","token_type":"Bearer","expires_in":3600}`)
		})

		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), os.DirFS(".")),
			WithBrowser(false),
			WithIO(nil, nil),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=gui-state&code=gui-code", nil
			}),
		).(*svc)
		s.state = "gui-state"

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if token.AccessToken != "gui-token" {
			t.Errorf("AccessToken = %q, want gui-token", token.AccessToken)
		}
	})

	t.Run("no browser callback wins race", func(t *testing.T) {
		redirectURL := fmt.Sprintf("http://%s", ephemeralAddr(t))

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"forwarded-token","token_type":"Bearer","expires_in":3600}`)
		})

		pr, pw := io.Pipe()
		t.Cleanup(func() {
			_ = pw.Close()
			_ = pr.Close()
		})

		s := NewY2BService(
			WithCredential(validCredentialJSONWithTokenURL(redirectURL, tokenServer.URL), os.DirFS(".")),
			WithBrowser(false),
			WithIO(pr, io.Discard),
			WithOnAuthURL(func(string) {
				go func() {
					resp, reqErr := http.Get(redirectURL + "/?state=race-state&code=forwarded-code")
					if reqErr == nil {
						_ = resp.Body.Close()
					}
				}()
			}),
		).(*svc)
		s.state = "race-state"

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if token.AccessToken != "forwarded-token" {
			t.Errorf("AccessToken = %q, want forwarded-token", token.AccessToken)
		}
	})
}

func TestResolveScopes(t *testing.T) {
	tests := []struct {
		name    string
		scopes  []string
		want    []string
		wantErr string
	}{
		{
			name:   "resolves default scope names",
			scopes: DefaultScopeNames,
			want:   DefaultScopes,
		},
		{
			name:    "rejects empty scopes",
			wantErr: "scopes cannot be empty",
		},
		{
			name:   "resolves canonical short names, trims, and deduplicates",
			scopes: []string{" Readonly ", "Youtube", "Readonly", "ForceSsl", "ChannelMembershipsCreator", "Upload", "Partner", "PartnerChannelAudit"},
			want: []string{
				youtube.YoutubeReadonlyScope,
				youtube.YoutubeScope,
				youtube.YoutubeForceSslScope,
				youtube.YoutubeChannelMembershipsCreatorScope,
				youtube.YoutubeUploadScope,
				youtube.YoutubepartnerScope,
				youtube.YoutubepartnerChannelAuditScope,
			},
		},
		{
			name:    "rejects empty scopes after trimming",
			scopes:  []string{"", "   "},
			wantErr: "scopes cannot be empty",
		},
		{
			name:    "rejects unsupported short name",
			scopes:  []string{"invalid-scope"},
			wantErr: "unsupported scope",
		},
		{
			name:    "rejects full https URL",
			scopes:  []string{youtube.YoutubeReadonlyScope},
			wantErr: "unsupported scope",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveScopes(tt.scopes)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ResolveScopes() error = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveScopes() unexpected error = %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ResolveScopes() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWithScopes(t *testing.T) {
	cred := validCredentialJSON("http://localhost")
	readonlyScopes := []string{youtube.YoutubeReadonlyScope}
	tests := []struct {
		name       string
		opts       []Option
		wantScopes []string
	}{
		{
			name: "WithScopes before WithCredential",
			opts: []Option{
				WithScopes(readonlyScopes),
				WithCredential(cred, fstest.MapFS{}),
			},
			wantScopes: readonlyScopes,
		},
		{
			name: "WithScopes after WithCredential",
			opts: []Option{
				WithCredential(cred, fstest.MapFS{}),
				WithScopes(readonlyScopes),
			},
			wantScopes: readonlyScopes,
		},
		{
			name: "empty slice before WithCredential keeps default Scopes",
			opts: []Option{
				WithScopes(nil),
				WithCredential(cred, fstest.MapFS{}),
			},
			wantScopes: DefaultScopes,
		},
		{
			name: "empty slice after WithScopes resets to default Scopes",
			opts: []Option{
				WithCredential(cred, fstest.MapFS{}),
				WithScopes(readonlyScopes),
				WithScopes([]string{}),
			},
			wantScopes: DefaultScopes,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewY2BService(tt.opts...).(*svc)
			if s.credErr != nil {
				t.Fatalf("unexpected credErr: %v", s.credErr)
			}
			if !slices.Equal(s.oauthConfig.Scopes, tt.wantScopes) {
				t.Errorf("oauthConfig.Scopes = %v, want %v", s.oauthConfig.Scopes, tt.wantScopes)
			}
		})
	}
}

func TestSvc_ForceLogin(t *testing.T) {
	t.Run("WithForceLogin ignores valid stored token and saves new encrypted token and client secret", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		tokenServer := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"fresh-forced-token","refresh_token":"fresh-refresh","token_type":"Bearer","expires_in":3600}`)
		})

		expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
		storedToken := `{"access_token":"old-valid-token","refresh_token":"old-refresh","token_type":"Bearer","expiry":"` + expiry + `"}`

		var gotAuthURL string
		s := NewY2BService(
			WithContext(t.Context()),
			WithCredential(validCredentialJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), fstest.MapFS{}),
			WithToken(storedToken, fstest.MapFS{}),
			WithScopes([]string{youtube.YoutubeReadonlyScope}),
			WithForceLogin(true),
			WithSaveCredential(true),
			WithBrowser(false),
			WithOnAuthURL(func(u string) { gotAuthURL = u }),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=forced-state&code=forced-code", nil
			}),
		).(*svc)
		s.state = "forced-state"

		ytSvc, err := s.GetService()
		if err != nil {
			t.Fatalf("GetService() error = %v", err)
		}
		if ytSvc == nil {
			t.Fatal("GetService() returned nil service")
		}
		if !strings.Contains(gotAuthURL, url.QueryEscape(youtube.YoutubeReadonlyScope)) {
			t.Errorf("authURL = %q, want readonly scope", gotAuthURL)
		}
		if s.token == nil || s.token.AccessToken != "fresh-forced-token" {
			t.Errorf("s.token = %+v, want fresh-forced-token", s.token)
		}

		rawTok, err := os.ReadFile(filepath.Join(xdg, "yutu", DefaultTokenFile))
		if err != nil {
			t.Fatalf("ReadFile(token) error = %v", err)
		}
		if !utils.IsEncrypted(rawTok) {
			t.Fatal("expected token file to be encrypted")
		}
		plainTok, err := utils.Decrypt(rawTok)
		if err != nil {
			t.Fatalf("Decrypt(token) error = %v", err)
		}
		if !strings.Contains(string(plainTok), "fresh-forced-token") {
			t.Errorf("decrypted token = %q, want fresh-forced-token", plainTok)
		}

		rawCred, err := os.ReadFile(filepath.Join(xdg, "yutu", DefaultCredentialFile))
		if err != nil {
			t.Fatalf("ReadFile(cred) error = %v", err)
		}
		if !utils.IsEncrypted(rawCred) {
			t.Fatal("expected client secret file to be encrypted")
		}
	})

	t.Run("WithForceLogin handles non-interactive and missing client secret errors", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
		storedToken := `{"access_token":"old-valid-token","token_type":"Bearer","expiry":"` + expiry + `"}`

		// Non-interactive returns ErrAuthRequired even with a valid stored token.
		sNonInteractive := NewY2BService(
			WithCredential(validCredentialJSON("http://localhost"), fstest.MapFS{}),
			WithToken(storedToken, fstest.MapFS{}),
			WithForceLogin(true),
			WithInteractive(false),
		)
		if _, err := sNonInteractive.GetService(); !errors.Is(err, ErrAuthRequired) {
			t.Errorf("non-interactive GetService() error = %v, want ErrAuthRequired", err)
		}

		// Missing client secret fails.
		sNoCred := NewY2BService(
			WithCredential("", fstest.MapFS{}),
			WithForceLogin(true),
		)
		if _, err := sNoCred.GetService(); err == nil {
			t.Fatal("GetService() with missing client secret expected error, got nil")
		}
	})
}

func TestSvc_Status(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	past := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	t.Run("missing client secret and token", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")
		if err := utils.DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}

		st, err := NewY2BService(
			WithContext(t.Context()),
			WithCredential("", fstest.MapFS{}),
			WithToken("", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "missing" {
			t.Errorf("Status = %q, want missing", st.Status)
		}
		if st.Credential != "missing" || st.Token != "missing" {
			t.Errorf("sources = cred:%q token:%q, want missing/missing", st.Credential, st.Token)
		}
	})

	t.Run("valid encrypted file token with scopes and channel", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		credPath := filepath.Join(xdg, "yutu", DefaultCredentialFile)
		tokPath := filepath.Join(xdg, "yutu", DefaultTokenFile)
		if err := utils.WriteEncryptedFile(credPath, []byte(validCredentialJSON("http://localhost")), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(cred) error = %v", err)
		}
		tokJSON, _ := json.Marshal(&oauth2.Token{
			AccessToken:  "valid-access-token",
			RefreshToken: "valid-refresh-token",
			TokenType:    "Bearer",
			Expiry:       future,
		})
		if err := utils.WriteEncryptedFile(tokPath, tokJSON, 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(token) error = %v", err)
		}

		tokenInfoClient := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if got := r.URL.Query().Get("access_token"); got != "valid-access-token" {
					t.Errorf("tokeninfo access_token = %q, want valid-access-token", got)
				}
				body, _ := json.Marshal(map[string]any{
					"expires_in": 3600,
					"scope":      youtube.YoutubeReadonlyScope + " " + youtube.YoutubeScope,
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}),
		}

		st, err := NewY2BService(
			WithContext(context.WithValue(t.Context(), oauth2.HTTPClient, tokenInfoClient)),
			WithCredential("", fstest.MapFS{}),
			WithToken("", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "valid" {
			t.Errorf("Status = %q, want valid", st.Status)
		}
		if st.Credential != credPath || !st.CredentialEncrypted || st.ClientID != "test-client-id" {
			t.Errorf("Credential fields = %+v", st)
		}
		if st.Token != tokPath || !st.TokenEncrypted {
			t.Errorf("Token fields = %+v", st)
		}
		if st.Expiry == nil || !st.Expiry.Equal(future) {
			t.Errorf("Expiry = %v, want %v", st.Expiry, future)
		}
		wantScopes := []string{"Readonly", "Youtube"}
		if !slices.Equal(st.Scopes, wantScopes) {
			t.Errorf("Scopes = %v, want %v", st.Scopes, wantScopes)
		}

		// Verify JSON and YAML rendering works cleanly.
		var jsonBuf, yamlBuf bytes.Buffer
		if err := utils.PrintJSON(st, &jsonBuf); err != nil {
			t.Fatalf("PrintJSON(status) error = %v", err)
		}
		if err := utils.PrintYAML(st, &yamlBuf); err != nil {
			t.Fatalf("PrintYAML(status) error = %v", err)
		}
		if !strings.Contains(jsonBuf.String(), `"status":"valid"`) {
			t.Errorf("unexpected JSON output: %s", jsonBuf.String())
		}
		if !strings.Contains(yamlBuf.String(), "status: valid") {
			t.Errorf("unexpected YAML output: %s", yamlBuf.String())
		}
	})

	t.Run("expired refreshable token refreshes for scopes", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		mockClient := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/token" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"access_token":"refreshed-tok","token_type":"Bearer","expires_in":3600}`)),
					}, nil
				}
				if got := r.URL.Query().Get("access_token"); got != "refreshed-tok" {
					t.Errorf("tokeninfo access_token = %q, want refreshed-tok", got)
				}
				body, _ := json.Marshal(map[string]any{
					"expires_in": 3600,
					"scope":      youtube.YoutubeReadonlyScope,
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(body)),
				}, nil
			}),
		}

		expiredTok, _ := json.Marshal(&oauth2.Token{
			AccessToken:  "old-expired",
			RefreshToken: "refresh-123",
			TokenType:    "Bearer",
			Expiry:       past,
		})

		st, err := NewY2BService(
			WithContext(context.WithValue(t.Context(), oauth2.HTTPClient, mockClient)),
			WithCredential(validCredentialJSONWithTokenURL("http://localhost", "https://oauth2.example/token"), fstest.MapFS{}),
			WithToken(string(expiredTok), fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "expired (refreshable)" {
			t.Errorf("Status = %q, want expired (refreshable)", st.Status)
		}
		if !slices.Equal(st.Scopes, []string{"Readonly"}) {
			t.Errorf("Scopes = %v, want [Readonly]", st.Scopes)
		}
	})

	t.Run("expired non-refreshable, invalid, and source types", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")

		expiredNoRefresh, _ := json.Marshal(&oauth2.Token{
			AccessToken: "expired-only",
			TokenType:   "Bearer",
			Expiry:      past,
		})
		stExpired, err := NewY2BService(
			WithContext(t.Context()),
			WithCredential(validCredentialJSON("http://localhost"), fstest.MapFS{}),
			WithToken(string(expiredNoRefresh), fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status(expired) error = %v", err)
		}
		if stExpired.Status != "expired" {
			t.Errorf("Status = %q, want expired", stExpired.Status)
		}
		if stExpired.Credential != "inline" || stExpired.Token != "inline" {
			t.Errorf("inline sources = cred:%q token:%q, want inline/inline", stExpired.Credential, stExpired.Token)
		}

		// Invalid malformed token.
		stInvalid, err := NewY2BService(
			WithContext(t.Context()),
			WithCredential("", fstest.MapFS{}),
			WithToken("{bad-json", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status(invalid) error = %v", err)
		}
		if stInvalid.Status != "invalid" || stInvalid.TokenError == "" {
			t.Errorf("invalid status = %+v", stInvalid)
		}

		// Env & access_token sources + offline degradation.
		t.Setenv("YUTU_CREDENTIAL", validCredentialJSON("http://localhost"))
		offlineClient := &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("network unreachable")
			}),
		}
		stEnv, err := NewY2BService(
			WithContext(context.WithValue(t.Context(), oauth2.HTTPClient, offlineClient)),
			WithCredential("", fstest.MapFS{}),
			WithToken("ya29.raw-access-token", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status(offline) error = %v", err)
		}
		if stEnv.Status != "valid" {
			t.Errorf("Status = %q, want valid", stEnv.Status)
		}
		if stEnv.Credential != "env" {
			t.Errorf("Credential = %q, want env", stEnv.Credential)
		}
		if stEnv.Token != "access_token" {
			t.Errorf("Token = %q, want access_token", stEnv.Token)
		}
		if stEnv.Scopes != nil {
			t.Errorf("expected nil Scopes offline, got Scopes=%v", stEnv.Scopes)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSvc_Logout(t *testing.T) {
	t.Run("revokes token, removes token files and encrypted client secret, clears encryption key", func(t *testing.T) {
		xdg := t.TempDir()
		cwd := t.TempDir()
		explicitDir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_CREDENTIAL", "")
		t.Setenv("YUTU_TOKEN", "")
		t.Chdir(cwd)

		cfgCredPath := filepath.Join(xdg, "yutu", DefaultCredentialFile)
		cfgTokPath := filepath.Join(xdg, "yutu", DefaultTokenFile)
		cwdTokPath := filepath.Join(cwd, DefaultTokenFile)
		explicitTokPath := filepath.Join(explicitDir, "custom.token.json")

		if err := utils.WriteEncryptedFile(cfgCredPath, []byte(validCredentialJSON("http://localhost")), 0o600); err != nil {
			t.Fatalf("write encrypted cred: %v", err)
		}
		tokBytes, _ := json.Marshal(&oauth2.Token{
			AccessToken:  "access-to-revoke",
			RefreshToken: "refresh-to-revoke",
			TokenType:    "Bearer",
		})
		if err := utils.WriteEncryptedFile(cfgTokPath, tokBytes, 0o600); err != nil {
			t.Fatalf("write config token: %v", err)
		}
		if err := utils.WriteFileAtomic(cwdTokPath, tokBytes, 0o600); err != nil {
			t.Fatalf("write cwd token: %v", err)
		}
		if err := utils.WriteFileAtomic(explicitTokPath, tokBytes, 0o600); err != nil {
			t.Fatalf("write explicit token: %v", err)
		}

		var revokedToken string
		revokeClient := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost {
					t.Errorf("revoke method = %s, want POST", r.Method)
				}
				if r.URL.String() != revokeURL {
					t.Errorf("revoke URL = %q, want %q", r.URL.String(), revokeURL)
				}
				_ = r.ParseForm()
				revokedToken = r.FormValue("token")
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}),
		}

		var out bytes.Buffer
		err := NewY2BService(
			WithContext(context.WithValue(t.Context(), oauth2.HTTPClient, revokeClient)),
			WithToken(explicitTokPath, nil),
			WithIO(nil, &out),
		).Logout()
		if err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		if revokedToken != "refresh-to-revoke" {
			t.Errorf("revoked token = %q, want refresh-to-revoke", revokedToken)
		}
		outStr := out.String()
		for _, want := range []string{"Token revoked: true", explicitTokPath, cfgTokPath, cwdTokPath} {
			if !strings.Contains(outStr, want) {
				t.Errorf("Logout() output missing %q:\n%s", want, outStr)
			}
		}
		for _, p := range []string{explicitTokPath, cfgTokPath, cwdTokPath} {
			if _, statErr := os.Stat(p); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("expected %q to be deleted, stat err = %v", p, statErr)
			}
		}
		if _, statErr := os.Stat(cfgCredPath); statErr != nil {
			t.Errorf("expected encrypted client secret preserved, stat err = %v", statErr)
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})

	t.Run("preserves plaintext client secret and succeeds offline or on HTTP error", func(t *testing.T) {
		tests := []struct {
			name   string
			client *http.Client
		}{
			{
				name: "offline network error",
				client: &http.Client{
					Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return nil, errors.New("offline")
					}),
				},
			},
			{
				name: "revoke endpoint returns 400",
				client: &http.Client{
					Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return &http.Response{
							StatusCode: http.StatusBadRequest,
							Body:       io.NopCloser(strings.NewReader(`{"error":"invalid_token"}`)),
						}, nil
					}),
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				xdg := t.TempDir()
				t.Setenv("XDG_CONFIG_HOME", xdg)
				t.Setenv("YUTU_TOKEN", "")
				t.Chdir(t.TempDir())

				var logBuf bytes.Buffer
				oldLogger := slog.Default()
				slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn})))
				t.Cleanup(func() { slog.SetDefault(oldLogger) })

				cfgCredPath := filepath.Join(xdg, "yutu", DefaultCredentialFile)
				cfgTokPath := filepath.Join(xdg, "yutu", DefaultTokenFile)
				if err := utils.WriteFileAtomic(cfgCredPath, []byte(validCredentialJSON("http://localhost")), 0o600); err != nil {
					t.Fatalf("write plain cred: %v", err)
				}
				if err := utils.WriteEncryptedFile(cfgTokPath, []byte(`{"access_token":"tok"}`), 0o600); err != nil {
					t.Fatalf("write encrypted token: %v", err)
				}

				var out bytes.Buffer
				if err := NewY2BService(
					WithContext(context.WithValue(t.Context(), oauth2.HTTPClient, tt.client)),
					WithToken("", nil),
					WithIO(nil, &out),
				).Logout(); err != nil {
					t.Fatalf("Logout() error = %v", err)
				}
				outStr := out.String()
				if !strings.Contains(outStr, "Token revoked: false") {
					t.Errorf("expected Token revoked: false in:\n%s", outStr)
				}
				if !strings.Contains(logBuf.String(), "failed to revoke token") {
					t.Errorf("expected revocation warning log, got %q", logBuf.String())
				}
				if _, err := os.Stat(cfgTokPath); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected token file removed, stat err = %v", err)
				}
				if _, err := os.Stat(cfgCredPath); err != nil {
					t.Errorf("expected plaintext client secret preserved, stat err = %v", err)
				}
			})
		}
	})

	t.Run("idempotent when nothing exists and deduplicates identical paths", func(t *testing.T) {
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("YUTU_TOKEN", "")
		t.Chdir(t.TempDir())

		var out bytes.Buffer
		if err := NewY2BService(WithContext(t.Context()), WithToken("", nil), WithIO(nil, &out)).Logout(); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		outStr := out.String()
		for _, want := range []string{"Token revoked: false", "Removed files: none"} {
			if !strings.Contains(outStr, want) {
				t.Errorf("Logout() output missing %q:\n%s", want, outStr)
			}
		}

		// Duplicate explicit path == ConfigDir token path.
		cfgTokPath := filepath.Join(xdg, "yutu", DefaultTokenFile)
		if err := utils.WriteFileAtomic(cfgTokPath, []byte(`{}`), 0o600); err != nil {
			t.Fatalf("write token: %v", err)
		}
		var out2 bytes.Buffer
		if err := NewY2BService(WithContext(t.Context()), WithToken(cfgTokPath, nil), WithIO(nil, &out2)).Logout(); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		if count := strings.Count(out2.String(), cfgTokPath); count != 1 {
			t.Errorf("expected %q once in output (got %d):\n%s", cfgTokPath, count, out2.String())
		}
	})
}
