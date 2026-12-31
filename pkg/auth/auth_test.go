// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"context"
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
	"google.golang.org/api/youtubeanalytics/v2"
)

func clientJSON(clientID, redirectURL, tokenURL string) string {
	client := map[string]map[string]any{
		"installed": {
			"client_id":                   clientID,
			"project_id":                  "test-project",
			"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
			"token_uri":                   tokenURL,
			"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
			"client_secret":               "test-secret",
			"redirect_uris":               []string{redirectURL},
		},
	}
	b, _ := json.Marshal(client)
	return string(b)
}

func validClientJSON(redirectURL string) string {
	return clientJSON("test-client-id", redirectURL, "https://oauth2.googleapis.com/token")
}

func validClientJSONWithTokenURL(redirectURL, tokenURL string) string {
	return clientJSON("test-client-id", redirectURL, tokenURL)
}

func isolateAuthEnv(t *testing.T) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("YUTU_CLIENT", "")
	t.Setenv("YUTU_TOKEN", "")
	return filepath.Join(xdg, "yutu")
}

func newReadOnlyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("chmod temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	return dir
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

func newTokenServer(t *testing.T, accessToken string) *httptest.Server {
	t.Helper()
	return newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600}`, accessToken)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func withRoundTripClient(t *testing.T, fn roundTripFunc) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: fn})
}

func TestWithOAuthClient(t *testing.T) {
	expectedScopes := []string{
		youtube.YoutubeScope,
		youtube.YoutubeForceSslScope,
		youtube.YoutubeChannelMembershipsCreatorScope,
	}

	tests := []struct {
		name            string
		client          string
		wantRedirectURL string
		wantErr         bool
	}{
		{
			name:            "default redirect URL when client omits port",
			client:          validClientJSON("http://localhost"),
			wantRedirectURL: DefaultRedirectURL,
		},
		{
			name:            "preserves explicit port from client",
			client:          validClientJSON("http://127.0.0.1:9000"),
			wantRedirectURL: "http://127.0.0.1:9000",
		},
		{
			name:    "invalid JSON",
			client:  "not-a-json",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateAuthEnv(t)
			s := NewY2BService(WithContext(t.Context()), WithOAuthClient(tt.client, fstest.MapFS{})).(*svc)
			if tt.wantErr {
				if s.clientErr == nil || s.clientErr.Error() == "" {
					t.Fatalf("clientErr = %v, want non-empty error", s.clientErr)
				}
				return
			}
			if s.clientErr != nil {
				t.Fatalf("clientErr = %v", s.clientErr)
			}
			if s.oauthConfig == nil {
				t.Fatal("oauthConfig = nil, want non-nil")
			}
			if s.oauthConfig.ClientID != "test-client-id" || s.oauthConfig.ClientSecret != "test-secret" {
				t.Errorf("oauthConfig client = (%q, %q), want (test-client-id, test-secret)", s.oauthConfig.ClientID, s.oauthConfig.ClientSecret)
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
		isolateAuthEnv(t)
		s := NewY2BService(WithContext(t.Context()), WithOAuthClient("not-a-valid-json-or-b64", fstest.MapFS{})).(*svc)
		_, err := s.GetService()
		if err == nil || !strings.Contains(err.Error(), parseClientFailed) {
			t.Fatalf("GetService() error = %v, want substring %q", err, parseClientFailed)
		}
	})

	t.Run("valid cached token", func(t *testing.T) {
		isolateAuthEnv(t)
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
			WithToken(`{"access_token":"cached-token","token_type":"Bearer","expiry":"`+expiry+`"}`, fstest.MapFS{}),
		)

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
			name:      "direct raw access token without client",
			envVal:    "ya29.pre-obtained-access-token",
			wantToken: "ya29.pre-obtained-access-token",
		},
		{
			name:      "direct valid JSON token without client",
			envVal:    `{"access_token":"cached-json-token","token_type":"Bearer","expiry":"` + expiry + `"}`,
			wantToken: "cached-json-token",
		},
	}

	for _, tt := range directTokenTests {
		t.Run(tt.name, func(t *testing.T) {
			isolateAuthEnv(t)
			t.Setenv("YUTU_TOKEN", tt.envVal)

			var gotAuth string
			srv := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[]}`)
			})

			s := NewY2BService(
				WithContext(t.Context()),
				WithOAuthClient("invalid-or-missing-client", fstest.MapFS{}),
				WithToken("", fstest.MapFS{}),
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
				WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
				WithInteractive(false),
			},
			wantErr: ErrAuthRequired,
		},
		{
			name: "non-interactive malformed token wraps underlying error",
			opts: []Option{
				WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
				WithToken("{bad-json", fstest.MapFS{}),
				WithInteractive(false),
			},
			wantErr:     ErrAuthRequired,
			wantWrapped: true,
		},
		{
			name: "non-interactive expired unrefreshable token returns ErrAuthRequired",
			opts: []Option{
				WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
				WithToken(`{"access_token":"expired","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`, fstest.MapFS{}),
				WithInteractive(false),
			},
			wantErr: ErrAuthRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateAuthEnv(t)
			s := NewY2BService(append([]Option{WithContext(t.Context())}, tt.opts...)...).(*svc)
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
		isolateAuthEnv(t)
		tokenServer := newTokenServer(t, "reauthed-token")

		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), fstest.MapFS{}),
			WithToken(`{"access_token":"expired","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`, fstest.MapFS{}),
			WithBrowser(false),
			WithIO(nil, nil),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=reauth-state&code=reauth-code", nil
			}),
		).(*svc)
		s.state = "reauth-state"

		client, err := s.refreshClient()
		if err != nil || client == nil {
			t.Fatalf("refreshClient() = (%v, %v), want non-nil client and nil error", client, err)
		}
		if s.token == nil || s.token.AccessToken != "reauthed-token" {
			t.Errorf("s.token = %+v, want AccessToken reauthed-token", s.token)
		}
	})

	t.Run("refresh succeeds even when saving token fails", func(t *testing.T) {
		isolateAuthEnv(t)
		t.Setenv("XDG_CONFIG_HOME", newReadOnlyDir(t))
		tokenServer := newTokenServer(t, "refreshed-token")

		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL("http://localhost", tokenServer.URL), fstest.MapFS{}),
			WithToken(`{"access_token":"expired","refresh_token":"refresh-xyz","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`, fstest.MapFS{}),
			WithInteractive(false),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil || client == nil {
			t.Fatalf("refreshClient() = (%v, %v), want non-nil client and nil error", client, err)
		}
		if s.token == nil || s.token.AccessToken != "refreshed-token" {
			t.Errorf("s.token = %+v, want AccessToken refreshed-token", s.token)
		}
	})

	t.Run("valid token returns static client even if OAuth client config fails", func(t *testing.T) {
		isolateAuthEnv(t)
		expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(`{"not_oauth":"json"}`, fstest.MapFS{}),
			WithToken(`{"access_token":"still-valid","token_type":"Bearer","expiry":"`+expiry+`"}`, fstest.MapFS{}),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil || client == nil {
			t.Fatalf("refreshClient() = (%v, %v), want non-nil client and nil error", client, err)
		}
	})

	t.Run("refresh updates s.token and saves encrypted token to ConfigDir", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		tokenServer := newTokenServer(t, "saved-token")

		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL("http://localhost", tokenServer.URL), fstest.MapFS{}),
			WithToken(`{"access_token":"expired","refresh_token":"refresh-xyz","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`, fstest.MapFS{}),
			WithInteractive(false),
		).(*svc)

		client, err := s.refreshClient()
		if err != nil || client == nil {
			t.Fatalf("refreshClient() = (%v, %v), want non-nil client and nil error", client, err)
		}
		if s.token == nil || s.token.AccessToken != "saved-token" {
			t.Errorf("s.token = %+v, want AccessToken saved-token", s.token)
		}

		raw, err := os.ReadFile(filepath.Join(cfgDir, DefaultTokenFile))
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		if !utils.IsEncrypted(raw) {
			t.Fatal("expected saved token file to be encrypted")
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

func TestSvc_StartWebServer(t *testing.T) {
	t.Run("invalid URL", func(t *testing.T) {
		s := NewY2BService(WithContext(t.Context())).(*svc)
		s.state = "state"
		if _, _, err := s.startWebServer("://bad-url"); err == nil {
			t.Fatal("startWebServer() error = nil, want non-nil")
		}
	})

	t.Run("port conflict", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to listen on random port: %v", err)
		}
		t.Cleanup(func() { _ = ln.Close() })

		s := NewY2BService(WithContext(t.Context())).(*svc)
		s.state = "state"
		if _, _, err = s.startWebServer("http://" + ln.Addr().String()); err == nil {
			t.Fatal("expected error due to port conflict, got nil")
		}
	})

	t.Run("state mismatch", func(t *testing.T) {
		redirectURL := "http://" + ephemeralAddr(t)
		s := NewY2BService(WithContext(t.Context())).(*svc)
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
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
		select {
		case <-codeCh:
			t.Fatal("expected no code to be sent on state mismatch")
		default:
		}
	})

	t.Run("success", func(t *testing.T) {
		redirectURL := "http://" + ephemeralAddr(t)
		s := NewY2BService(WithContext(t.Context())).(*svc)
		s.state = "test-state"
		codeCh, closeServer, err := s.startWebServer(redirectURL)
		if err != nil {
			t.Fatalf("startWebServer() error = %v", err)
		}
		t.Cleanup(func() { _ = closeServer() })

		go func() {
			if resp, reqErr := http.Get(redirectURL + "/?state=test-state&code=auth-code-123"); reqErr == nil {
				_ = resp.Body.Close()
			}
		}()

		select {
		case code := <-codeCh:
			if code != "auth-code-123" {
				t.Errorf("code = %q, want auth-code-123", code)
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
			name:           "read error",
			in:             iotest.ErrReader(errors.New("read error")),
			wantErrContain: "read prompt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			s := NewY2BService(WithContext(t.Context()), WithIO(tt.in, &out)).(*svc)
			s.state = tt.state

			code, err := s.getCodeFromPrompt("http://example.com/auth", "http://localhost:8216")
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
			for _, sub := range tt.wantOutContain {
				if !strings.Contains(out.String(), sub) {
					t.Errorf("output = %q, want substring %q", out.String(), sub)
				}
			}
		})
	}
}

func TestSvc_WaitForCode(t *testing.T) {
	t.Run("context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		s := NewY2BService(WithContext(ctx), WithCallbackTimeout(time.Hour)).(*svc)
		if _, err := s.waitForCode(make(chan string)); !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForCode() error = %v, want context.Canceled", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s := NewY2BService(WithContext(t.Context()), WithCallbackTimeout(2*time.Minute)).(*svc)
			_, err := s.waitForCode(make(chan string))
			if err == nil || !strings.Contains(err.Error(), "authorization timed out after 2m0s") {
				t.Fatalf("waitForCode() error = %v, want authorization timed out after 2m0s", err)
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
	t.Run("linear flows", func(t *testing.T) {
		tests := []struct {
			name      string
			sshConn   string
			failToken bool
			opts      []Option
			state     string
			wantTok   string
			wantErr   string
		}{
			{
				name: "prompt fallback success",
				opts: []Option{
					WithIO(strings.NewReader("http://localhost:8216/?state=test-state&code=manual-code\n"), io.Discard),
					WithOpenURL(func(string) error { return errors.New("browser unavailable") }),
				},
				state:   "test-state",
				wantTok: "web-token",
			},
			{
				name:      "exchange error",
				failToken: true,
				opts: []Option{
					WithIO(strings.NewReader("http://localhost:8216/?state=test-state&code=manual-code\n"), io.Discard),
					WithOpenURL(func(string) error { return errors.New("browser unavailable") }),
				},
				state:   "test-state",
				wantErr: exchangeFailed,
			},
			{
				name:    "remote SSH auto no browser",
				sshConn: "10.0.0.1 12345 10.0.0.2 22",
				opts: []Option{
					WithIO(strings.NewReader("http://localhost:8216/?state=ssh-state&code=ssh-code\n"), io.Discard),
				},
				state:   "ssh-state",
				wantTok: "ssh-token",
			},
			{
				name: "code provider",
				opts: []Option{
					WithBrowser(false),
					WithIO(nil, nil),
					WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
						return "http://localhost:8216/?state=gui-state&code=gui-code", nil
					}),
				},
				state:   "gui-state",
				wantTok: "gui-token",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if tt.sshConn != "" {
					t.Setenv("SSH_CONNECTION", tt.sshConn)
				}
				var tokenServer *httptest.Server
				if tt.failToken {
					tokenServer = newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
						http.Error(w, "bad token", http.StatusBadRequest)
					})
				} else {
					tokenServer = newTokenServer(t, tt.wantTok)
				}

				opts := append([]Option{
					WithContext(t.Context()),
					WithOAuthClient(validClientJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), fstest.MapFS{}),
				}, tt.opts...)
				s := NewY2BService(opts...).(*svc)
				s.state = tt.state

				tok, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("getTokenFromWeb() error = %v, want %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatalf("getTokenFromWeb() error = %v", err)
				}
				if tok.AccessToken != tt.wantTok {
					t.Errorf("AccessToken = %q, want %q", tok.AccessToken, tt.wantTok)
				}
			})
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
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), fstest.MapFS{}),
			WithBrowser(false),
			WithOpenURL(func(string) error {
				browserOpened = true
				return nil
			}),
			WithOnAuthURL(func(u string) { observedAuthURL = u }),
			WithIO(strings.NewReader("http://localhost:8216/?state=remote-state&code=4%2Fremote-code&scope=test\n"), io.Discard),
		).(*svc)
		s.state = "remote-state"

		token, err := s.getTokenFromWeb("http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if browserOpened {
			t.Error("expected openURL not to be called when WithBrowser(false)")
		}
		if observedAuthURL != "http://example.com/auth" || receivedCode != "4/remote-code" || token.AccessToken != "remote-token" {
			t.Errorf("got authURL=%q code=%q tok=%q", observedAuthURL, receivedCode, token.AccessToken)
		}
	})

	t.Run("no browser callback wins race", func(t *testing.T) {
		redirectURL := "http://" + ephemeralAddr(t)
		tokenServer := newTokenServer(t, "forwarded-token")

		pr, pw := io.Pipe()
		t.Cleanup(func() {
			_ = pw.Close()
			_ = pr.Close()
		})

		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL(redirectURL, tokenServer.URL), fstest.MapFS{}),
			WithBrowser(false),
			WithIO(pr, io.Discard),
			WithOnAuthURL(func(string) {
				go func() {
					if resp, reqErr := http.Get(redirectURL + "/?state=race-state&code=forwarded-code"); reqErr == nil {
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
			name:    "rejects unsupported scope",
			scopes:  []string{"invalid-scope"},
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
	client := validClientJSON("http://localhost")
	readonlyScopes := []string{youtube.YoutubeReadonlyScope}
	tests := []struct {
		name       string
		opts       []Option
		wantScopes []string
	}{
		{
			name:       "WithScopes before WithOAuthClient",
			opts:       []Option{WithScopes(readonlyScopes), WithOAuthClient(client, fstest.MapFS{})},
			wantScopes: readonlyScopes,
		},
		{
			name:       "WithScopes after WithOAuthClient",
			opts:       []Option{WithOAuthClient(client, fstest.MapFS{}), WithScopes(readonlyScopes)},
			wantScopes: readonlyScopes,
		},
		{
			name:       "nil slice keeps default Scopes",
			opts:       []Option{WithScopes(nil), WithOAuthClient(client, fstest.MapFS{})},
			wantScopes: DefaultScopes,
		},
		{
			name:       "empty slice resets to default Scopes",
			opts:       []Option{WithOAuthClient(client, fstest.MapFS{}), WithScopes(readonlyScopes), WithScopes([]string{})},
			wantScopes: DefaultScopes,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewY2BService(append([]Option{WithContext(t.Context())}, tt.opts...)...).(*svc)
			if s.clientErr != nil {
				t.Fatalf("unexpected clientErr: %v", s.clientErr)
			}
			if !slices.Equal(s.oauthConfig.Scopes, tt.wantScopes) {
				t.Errorf("oauthConfig.Scopes = %v, want %v", s.oauthConfig.Scopes, tt.wantScopes)
			}
		})
	}
}

func TestSvc_ForceLogin(t *testing.T) {
	expiry := time.Now().Add(time.Hour).Format(time.RFC3339)
	storedToken := `{"access_token":"old-valid-token","refresh_token":"old-refresh","token_type":"Bearer","expiry":"` + expiry + `"}`

	t.Run("ignores valid stored token and saves new encrypted token and client secret", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		tokenServer := newTokenServer(t, "fresh-forced-token")

		var gotAuthURL string
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSONWithTokenURL("http://127.0.0.1:0", tokenServer.URL), fstest.MapFS{}),
			WithToken(storedToken, fstest.MapFS{}),
			WithScopes([]string{youtube.YoutubeReadonlyScope}),
			WithForceLogin(true),
			WithSaveOAuthClient(true),
			WithBrowser(false),
			WithOnAuthURL(func(u string) { gotAuthURL = u }),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=forced-state&code=forced-code", nil
			}),
		).(*svc)
		s.state = "forced-state"

		ytSvc, err := s.GetService()
		if err != nil || ytSvc == nil {
			t.Fatalf("GetService() = (%v, %v), want non-nil service", ytSvc, err)
		}
		if !strings.Contains(gotAuthURL, url.QueryEscape(youtube.YoutubeReadonlyScope)) {
			t.Errorf("authURL = %q, want readonly scope", gotAuthURL)
		}
		if s.token == nil || s.token.AccessToken != "fresh-forced-token" {
			t.Errorf("s.token = %+v, want fresh-forced-token", s.token)
		}

		for _, name := range []string{DefaultTokenFile, DefaultClientFile} {
			raw, err := os.ReadFile(filepath.Join(cfgDir, name))
			if err != nil {
				t.Fatalf("ReadFile(%s) error = %v", name, err)
			}
			if !utils.IsEncrypted(raw) {
				t.Fatalf("expected %s to be encrypted", name)
			}
		}
	})

	t.Run("non-interactive returns ErrAuthRequired", func(t *testing.T) {
		isolateAuthEnv(t)
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
			WithToken(storedToken, fstest.MapFS{}),
			WithForceLogin(true),
			WithInteractive(false),
		)
		if _, err := s.GetService(); !errors.Is(err, ErrAuthRequired) {
			t.Errorf("GetService() error = %v, want ErrAuthRequired", err)
		}
	})

	t.Run("missing client secret fails", func(t *testing.T) {
		isolateAuthEnv(t)
		s := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient("", fstest.MapFS{}),
			WithForceLogin(true),
		)
		if _, err := s.GetService(); err == nil {
			t.Fatal("GetService() with missing client secret expected error, got nil")
		}
	})
}

func TestSvc_Status(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	past := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	t.Run("missing client secret and token", func(t *testing.T) {
		isolateAuthEnv(t)
		if err := utils.DeleteKey(); err != nil {
			t.Fatalf("DeleteKey() error = %v", err)
		}

		st, err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient("", fstest.MapFS{}),
			WithToken("", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "missing" || st.Client != "missing" || st.Token != "missing" {
			t.Errorf("Status() = %+v, want missing/missing/missing", st)
		}
	})

	t.Run("valid encrypted file token with scopes", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		clientPath := filepath.Join(cfgDir, DefaultClientFile)
		tokPath := filepath.Join(cfgDir, DefaultTokenFile)
		if err := utils.WriteEncryptedFile(clientPath, []byte(validClientJSON("http://localhost")), 0o600); err != nil {
			t.Fatalf("WriteEncryptedFile(client) error = %v", err)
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

		ctx := withRoundTripClient(t, func(r *http.Request) (*http.Response, error) {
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
		})

		st, err := NewY2BService(WithContext(ctx), WithOAuthClient("", fstest.MapFS{}), WithToken("", fstest.MapFS{})).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "valid" || st.Client != clientPath || !st.ClientEncrypted || st.ClientID != "test-client-id" || st.Token != tokPath || !st.TokenEncrypted {
			t.Errorf("Status() = %+v", st)
		}
		if st.Expiry == nil || !st.Expiry.Equal(future) {
			t.Errorf("Expiry = %v, want %v", st.Expiry, future)
		}
		if wantScopes := []string{"Readonly", "Youtube"}; !slices.Equal(st.Scopes, wantScopes) {
			t.Errorf("Scopes = %v, want %v", st.Scopes, wantScopes)
		}
	})

	t.Run("expired refreshable token refreshes for scopes", func(t *testing.T) {
		isolateAuthEnv(t)
		ctx := withRoundTripClient(t, func(r *http.Request) (*http.Response, error) {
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
			body, _ := json.Marshal(map[string]any{"expires_in": 3600, "scope": youtube.YoutubeReadonlyScope})
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(body)),
			}, nil
		})

		expiredTok, _ := json.Marshal(&oauth2.Token{
			AccessToken:  "old-expired",
			RefreshToken: "refresh-123",
			TokenType:    "Bearer",
			Expiry:       past,
		})

		st, err := NewY2BService(
			WithContext(ctx),
			WithOAuthClient(validClientJSONWithTokenURL("http://localhost", "https://oauth2.example/token"), fstest.MapFS{}),
			WithToken(string(expiredTok), fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "expired (refreshable)" || !slices.Equal(st.Scopes, []string{"Readonly"}) {
			t.Errorf("Status() = %+v, want expired (refreshable) with [Readonly]", st)
		}
	})

	t.Run("expired non-refreshable inline token", func(t *testing.T) {
		isolateAuthEnv(t)
		expiredNoRefresh, _ := json.Marshal(&oauth2.Token{
			AccessToken: "expired-only",
			TokenType:   "Bearer",
			Expiry:      past,
		})
		st, err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient(validClientJSON("http://localhost"), fstest.MapFS{}),
			WithToken(string(expiredNoRefresh), fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "expired" || st.Client != "inline" || st.Token != "inline" {
			t.Errorf("Status() = %+v, want expired inline/inline", st)
		}
	})

	t.Run("malformed token reports invalid", func(t *testing.T) {
		isolateAuthEnv(t)
		st, err := NewY2BService(
			WithContext(t.Context()),
			WithOAuthClient("", fstest.MapFS{}),
			WithToken("{bad-json", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "invalid" || st.TokenError == "" {
			t.Errorf("Status() = %+v, want invalid with TokenError", st)
		}
	})

	t.Run("env client and raw access token offline degradation", func(t *testing.T) {
		isolateAuthEnv(t)
		t.Setenv("YUTU_CLIENT", validClientJSON("http://localhost"))
		ctx := withRoundTripClient(t, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("network unreachable")
		})
		st, err := NewY2BService(
			WithContext(ctx),
			WithOAuthClient("", fstest.MapFS{}),
			WithToken("ya29.raw-access-token", fstest.MapFS{}),
		).Status()
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.Status != "valid" || st.Client != "env" || st.Token != "access_token" || st.Scopes != nil {
			t.Errorf("Status() = %+v, want valid env/access_token with nil Scopes", st)
		}
	})
}

func TestSvc_Logout(t *testing.T) {
	t.Run("revokes token, removes token files, preserves encrypted client secret and key", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		cwd := t.TempDir()
		explicitDir := t.TempDir()
		t.Chdir(cwd)

		cfgClientPath := filepath.Join(cfgDir, DefaultClientFile)
		cfgTokPath := filepath.Join(cfgDir, DefaultTokenFile)
		cwdTokPath := filepath.Join(cwd, DefaultTokenFile)
		explicitTokPath := filepath.Join(explicitDir, "custom.token.json")

		if err := utils.WriteEncryptedFile(cfgClientPath, []byte(validClientJSON("http://localhost")), 0o600); err != nil {
			t.Fatalf("write encrypted client: %v", err)
		}
		tokBytes, _ := json.Marshal(&oauth2.Token{
			AccessToken:  "access-to-revoke",
			RefreshToken: "refresh-to-revoke",
			TokenType:    "Bearer",
		})
		if err := utils.WriteEncryptedFile(cfgTokPath, tokBytes, 0o600); err != nil {
			t.Fatalf("write config token: %v", err)
		}
		for _, p := range []string{cwdTokPath, explicitTokPath} {
			if err := utils.WriteFileAtomic(p, tokBytes, 0o600); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}

		var revokedToken string
		ctx := withRoundTripClient(t, func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodPost || r.URL.String() != revokeURL {
				t.Errorf("revoke request = %s %s, want POST %s", r.Method, r.URL.String(), revokeURL)
			}
			_ = r.ParseForm()
			revokedToken = r.FormValue("token")
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
		})

		var out bytes.Buffer
		if err := NewY2BService(WithContext(ctx), WithToken(explicitTokPath, nil), WithIO(nil, &out)).Logout(); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		if revokedToken != "refresh-to-revoke" {
			t.Errorf("revoked token = %q, want refresh-to-revoke", revokedToken)
		}
		outStr := out.String()
		for _, want := range []string{"Token revoked: true", explicitTokPath, cfgTokPath} {
			if !strings.Contains(outStr, want) {
				t.Errorf("Logout() output missing %q:\n%s", want, outStr)
			}
		}
		for _, p := range []string{explicitTokPath, cfgTokPath} {
			if _, statErr := os.Stat(p); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("expected %q to be deleted, stat err = %v", p, statErr)
			}
		}
		if _, statErr := os.Stat(cwdTokPath); statErr != nil {
			t.Errorf("expected CWD token %q untouched, stat err = %v", cwdTokPath, statErr)
		}
		if _, statErr := os.Stat(cfgClientPath); statErr != nil {
			t.Errorf("expected encrypted client secret preserved, stat err = %v", statErr)
		}
		if got := utils.KeyBackend(); got != "keyring" {
			t.Errorf("KeyBackend() = %q, want keyring", got)
		}
	})

	t.Run("preserves plaintext client secret and succeeds offline or on HTTP error", func(t *testing.T) {
		tests := []struct {
			name string
			rt   roundTripFunc
		}{
			{
				name: "offline network error",
				rt:   func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") },
			},
			{
				name: "revoke endpoint returns 400",
				rt: func(*http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(strings.NewReader(`{"error":"invalid_token"}`)),
					}, nil
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cfgDir := isolateAuthEnv(t)
				t.Chdir(t.TempDir())

				var logBuf bytes.Buffer
				oldLogger := slog.Default()
				slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn})))
				t.Cleanup(func() { slog.SetDefault(oldLogger) })

				cfgClientPath := filepath.Join(cfgDir, DefaultClientFile)
				cfgTokPath := filepath.Join(cfgDir, DefaultTokenFile)
				if err := utils.WriteFileAtomic(cfgClientPath, []byte(validClientJSON("http://localhost")), 0o600); err != nil {
					t.Fatalf("write plain client: %v", err)
				}
				if err := utils.WriteEncryptedFile(cfgTokPath, []byte(`{"access_token":"tok"}`), 0o600); err != nil {
					t.Fatalf("write encrypted token: %v", err)
				}

				var out bytes.Buffer
				if err := NewY2BService(WithContext(withRoundTripClient(t, tt.rt)), WithToken("", nil), WithIO(nil, &out)).Logout(); err != nil {
					t.Fatalf("Logout() error = %v", err)
				}
				if !strings.Contains(out.String(), "Token revoked: false") {
					t.Errorf("expected Token revoked: false in:\n%s", out.String())
				}
				if !strings.Contains(logBuf.String(), "failed to revoke token") {
					t.Errorf("expected revocation warning log, got %q", logBuf.String())
				}
				if _, err := os.Stat(cfgTokPath); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected token file removed, stat err = %v", err)
				}
				if _, err := os.Stat(cfgClientPath); err != nil {
					t.Errorf("expected plaintext client secret preserved, stat err = %v", err)
				}
			})
		}
	})

	t.Run("idempotent when nothing exists", func(t *testing.T) {
		isolateAuthEnv(t)
		t.Chdir(t.TempDir())

		var out bytes.Buffer
		if err := NewY2BService(WithContext(t.Context()), WithToken("", nil), WithIO(nil, &out)).Logout(); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		for _, want := range []string{"Token revoked: false", "Removed files: none"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("Logout() output missing %q:\n%s", want, out.String())
			}
		}
	})

	t.Run("deduplicates identical paths", func(t *testing.T) {
		cfgDir := isolateAuthEnv(t)
		t.Chdir(t.TempDir())

		cfgTokPath := filepath.Join(cfgDir, DefaultTokenFile)
		if err := utils.WriteFileAtomic(cfgTokPath, []byte(`{}`), 0o600); err != nil {
			t.Fatalf("write token: %v", err)
		}
		var out bytes.Buffer
		if err := NewY2BService(WithContext(t.Context()), WithToken(cfgTokPath, nil), WithIO(nil, &out)).Logout(); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}
		if count := strings.Count(out.String(), cfgTokPath); count != 1 {
			t.Errorf("expected %q once in output (got %d):\n%s", cfgTokPath, count, out.String())
		}
	})
}

func TestResolveScopes_Analytics(t *testing.T) {
	got, err := ResolveScopes([]string{"AnalyticsReadonly", "AnalyticsMonetaryReadonly"})
	if err != nil {
		t.Fatalf("ResolveScopes() error = %v", err)
	}
	want := []string{
		youtubeanalytics.YtAnalyticsReadonlyScope,
		youtubeanalytics.YtAnalyticsMonetaryReadonlyScope,
	}
	if !slices.Equal(got, want) {
		t.Errorf("ResolveScopes() = %v, want %v", got, want)
	}
}

func TestSvc_GetAnalyticsService(t *testing.T) {
	t.Run("succeeds with access token", func(t *testing.T) {
		isolateAuthEnv(t)
		svc, err := NewY2BService(
			WithContext(t.Context()),
			WithToken("test-access-token", nil),
		).GetAnalyticsService()
		if err != nil {
			t.Fatalf("GetAnalyticsService() error = %v", err)
		}
		if svc == nil {
			t.Fatal("GetAnalyticsService() returned nil service")
		}
	})

	t.Run("returns error when credentials missing", func(t *testing.T) {
		isolateAuthEnv(t)
		t.Chdir(t.TempDir())
		_, err := NewY2BService(
			WithContext(t.Context()),
			WithInteractive(false),
			WithOAuthClient("", nil),
			WithToken("", nil),
		).GetAnalyticsService()
		if err == nil {
			t.Fatal("GetAnalyticsService() error = nil, want error")
		}
	})
}
