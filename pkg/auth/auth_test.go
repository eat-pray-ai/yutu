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
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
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

func withTempRoot(t *testing.T, dir string) {
	t.Helper()
	origRootDir := pkg.RootDir
	origRoot := pkg.Root
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("failed to open root: %v", err)
	}
	pkg.RootDir = &dir
	pkg.Root = root
	t.Cleanup(func() {
		pkg.RootDir = origRootDir
		pkg.Root = origRoot
		_ = root.Close()
	})
}

func TestSvc_GetOauthConfig(t *testing.T) {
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
			name: "default redirect URL and scopes",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
			},
			wantRedirectURL: "http://localhost",
		},
		{
			name: "custom redirect URL",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithRedirectURL("http://localhost:8216"),
			},
			wantRedirectURL: "http://localhost:8216",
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
			oauthConfig, err := s.getOauthConfig()
			if tt.wantErr {
				if err == nil || err.Error() == "" {
					t.Fatalf("getOauthConfig() error = %v, want non-empty error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("getOauthConfig() error = %v", err)
			}
			if oauthConfig.ClientID != "test-client-id" {
				t.Errorf("ClientID = %q, want %q", oauthConfig.ClientID, "test-client-id")
			}
			if oauthConfig.ClientSecret != "test-secret" {
				t.Errorf("ClientSecret = %q, want %q", oauthConfig.ClientSecret, "test-secret")
			}
			if oauthConfig.RedirectURL != tt.wantRedirectURL {
				t.Errorf("RedirectURL = %q, want %q", oauthConfig.RedirectURL, tt.wantRedirectURL)
			}
			if !slices.Equal(oauthConfig.Scopes, expectedScopes) {
				t.Errorf("Scopes = %v, want %v", oauthConfig.Scopes, expectedScopes)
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
			WithCacheToken(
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
			t.Setenv("YUTU_CACHE_TOKEN", tt.envVal)

			var gotAuth string
			srv := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[]}`)
			})

			s := NewY2BService(
				WithContext(t.Context()),
				WithCredential("invalid-or-missing-credential", os.DirFS(".")),
				WithCacheToken("", os.DirFS(".")),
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
		cacheToken  string
		wantErr     error
		wantWrapped bool
		errContains string
	}{
		{
			name: "invalid cached token without token file",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithCacheToken(
					`{"access_token":"expired-token","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
					os.DirFS("."),
				),
			},
			errContains: refreshTokenFailed,
		},
		{
			name: "non-interactive missing token returns ErrAuthRequired",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithNonInteractive(true),
			},
			wantErr: ErrAuthRequired,
		},
		{
			name: "non-interactive malformed token wraps underlying error",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithNonInteractive(true),
			},
			cacheToken:  "{bad-json",
			wantErr:     ErrAuthRequired,
			wantWrapped: true,
		},
		{
			name: "non-interactive expired unrefreshable token returns ErrAuthRequired",
			opts: []Option{
				WithCredential(validCredentialJSON("http://localhost"), os.DirFS(".")),
				WithCacheToken(
					`{"access_token":"expired","token_type":"Bearer","expiry":"2000-01-01T00:00:00Z"}`,
					os.DirFS("."),
				),
				WithNonInteractive(true),
			},
			wantErr: ErrAuthRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewY2BService(tt.opts...).(*svc)
			if tt.cacheToken != "" {
				s.CacheToken = tt.cacheToken
			}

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
			if tt.errContains != "" && !strings.Contains(err.Error(), tt.errContains) {
				t.Errorf("refreshClient() error = %v, want substring %q", err, tt.errContains)
			}
		})
	}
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
			if s.Credential != tt.want {
				t.Errorf("Credential = %q, want %q", s.Credential, tt.want)
			}
			if s.initErr != nil {
				t.Errorf("initErr = %v, want nil", s.initErr)
			}
		})
	}
}

func TestWithCacheToken(t *testing.T) {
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
			want:   `{"access_token":"env-token"}`,
		},
		{
			name:  "base64",
			input: base64.StdEncoding.EncodeToString([]byte(`{"access_token":"b64-token"}`)),
			want:  `{"access_token":"b64-token"}`,
		},
		{
			name:  "json",
			input: `{"access_token":"json-token"}`,
			want:  `{"access_token":"json-token"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envVal != "" {
				t.Setenv("YUTU_CACHE_TOKEN", tt.envVal)
			}
			s := NewY2BService(WithCacheToken(tt.input, os.DirFS("."))).(*svc)
			if s.CacheToken != tt.want {
				t.Errorf("CacheToken = %q, want %q", s.CacheToken, tt.want)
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

func TestSvc_SaveToken(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		tmpDir := t.TempDir()
		withTempRoot(t, tmpDir)

		s := NewY2BService().(*svc)
		s.tokenFile = "token.json"

		if err := s.saveToken(&oauth2.Token{AccessToken: "test-token"}); err != nil {
			t.Fatalf("saveToken() error = %v", err)
		}

		data, err := os.ReadFile(filepath.Join(tmpDir, "token.json"))
		if err != nil {
			t.Fatalf("failed to read saved token file: %v", err)
		}
		var savedToken oauth2.Token
		if err := json.Unmarshal(data, &savedToken); err != nil {
			t.Fatalf("failed to unmarshal saved token: %v", err)
		}
		if savedToken.AccessToken != "test-token" {
			t.Errorf("AccessToken = %q, want %q", savedToken.AccessToken, "test-token")
		}
	})

	t.Run("invalid path", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.Chmod(tmpDir, 0o555); err != nil {
			t.Fatalf("failed to chmod temp dir: %v", err)
		}
		withTempRoot(t, tmpDir)

		s := NewY2BService().(*svc)
		s.tokenFile = "token.json"

		if err := s.saveToken(&oauth2.Token{AccessToken: "abc"}); err == nil {
			t.Fatal("expected error from saveToken with read-only dir, got nil")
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

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		token, err := s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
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

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		_, err = s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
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
			WithNoBrowser(true),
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

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		token, err := s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if browserOpened {
			t.Error("expected openURL not to be called when WithNoBrowser(true)")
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

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		token, err := s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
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
			WithNoBrowser(true),
			WithIO(nil, nil),
			WithCodeProvider(func(_ context.Context, _, _ string) (string, error) {
				return "http://localhost:8216/?state=gui-state&code=gui-code", nil
			}),
		).(*svc)
		s.state = "gui-state"

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		token, err := s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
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
			WithNoBrowser(true),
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

		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			t.Fatalf("getOauthConfig() error = %v", err)
		}
		token, err := s.getTokenFromWeb(oauthConfig, "http://example.com/auth", "verifier")
		if err != nil {
			t.Fatalf("getTokenFromWeb() error = %v", err)
		}
		if token.AccessToken != "forwarded-token" {
			t.Errorf("AccessToken = %q, want forwarded-token", token.AccessToken)
		}
	})
}
