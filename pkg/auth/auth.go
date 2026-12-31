// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bufio"
	"cmp"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
	"google.golang.org/api/youtubeanalytics/v2"
)

const (
	createSvcFailed          = "create YouTube service"
	createAnalyticsSvcFailed = "create YouTube Analytics service"
	parseUrlFailed           = "parse redirect URL"
	stateMatchFailed         = "state doesn't match, possible CSRF attack"
	readPromptFailed         = "read prompt"
	exchangeFailed           = "exchange token"
	listenFailed             = "start web server"
	saveClientFailed         = "save client secret"
	saveTokenFailed          = "save token"
	parseTokenFailed         = "parse token"
	parseClientFailed        = "parse client secret"
	authTimeout              = "authorization timed out after %s"

	browserOpenedHint = "Your browser has been opened to an authorization URL. yutu will resume once authorization has been provided.\n%s\n"
	openBrowserHint   = "It seems that your browser is not open. Go to the following link in your browser:\n%s\n"
	manualInputHint   = "\nPaste the full redirect URL (e.g. '%s/?state=...&code=...') below:\n"

	revokeURL = "https://oauth2.googleapis.com/revoke"
)

var ErrAuthRequired = errors.New("interactive authentication required")

// authorizedPage is shown in the browser once the OAuth redirect is received.
// It must stay self-contained: the loopback server closes right after serving it.
//
//go:embed authorized.html
var authorizedPage []byte

// DefaultScopes is the default set of YouTube OAuth scopes requested by yutu.
var DefaultScopes = []string{
	youtube.YoutubeScope,
	youtube.YoutubeForceSslScope,
	youtube.YoutubeChannelMembershipsCreatorScope,
}

var scopeNames = map[string]string{
	"Youtube":                   youtube.YoutubeScope,
	"Readonly":                  youtube.YoutubeReadonlyScope,
	"ForceSsl":                  youtube.YoutubeForceSslScope,
	"ChannelMembershipsCreator": youtube.YoutubeChannelMembershipsCreatorScope,
	"Upload":                    youtube.YoutubeUploadScope,
	"Partner":                   youtube.YoutubepartnerScope,
	"PartnerChannelAudit":       youtube.YoutubepartnerChannelAuditScope,
	"AnalyticsReadonly":         youtubeanalytics.YtAnalyticsReadonlyScope,
	"AnalyticsMonetaryReadonly": youtubeanalytics.YtAnalyticsMonetaryReadonlyScope,
}

var (
	ScopeNames        = slices.Sorted(maps.Keys(scopeNames))
	DefaultScopeNames = formatScopes(DefaultScopes)
)

func formatScopes(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, len(raw))
	for i, s := range raw {
		out[i] = s
		for name, u := range scopeNames {
			if u == s {
				out[i] = name
				break
			}
		}
	}
	return out
}

func ResolveScopes(scopes []string) ([]string, error) {
	var resolved []string
	for _, raw := range scopes {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		canonical, ok := scopeNames[trimmed]
		if !ok {
			return nil, fmt.Errorf(
				"unsupported scope %q: choose from %s",
				trimmed, strings.Join(ScopeNames, ", "),
			)
		}
		if !slices.Contains(resolved, canonical) {
			resolved = append(resolved, canonical)
		}
	}
	if len(resolved) == 0 {
		return nil, errors.New("scopes cannot be empty")
	}
	return resolved, nil
}

type Status struct {
	ClientID        string     `json:"client_id,omitempty" yaml:"client_id,omitempty"`
	Client          string     `json:"client" yaml:"client"`
	ClientEncrypted bool       `json:"client_encrypted,omitzero" yaml:"client_encrypted,omitempty"`
	ClientError     string     `json:"client_error,omitempty" yaml:"client_error,omitempty"`
	Token           string     `json:"token" yaml:"token"`
	TokenEncrypted  bool       `json:"token_encrypted,omitzero" yaml:"token_encrypted,omitempty"`
	TokenError      string     `json:"token_error,omitempty" yaml:"token_error,omitempty"`
	Status          string     `json:"status" yaml:"status"`
	Expiry          *time.Time `json:"expiry,omitzero" yaml:"expiry,omitempty"`
	Scopes          []string   `json:"scopes,omitempty" yaml:"scopes,omitempty"`
}

func (s *svc) GetService() (*youtube.Service, error) {
	client, err := s.refreshClient()
	if err != nil {
		return nil, err
	}
	service, err := youtube.NewService(s.ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", createSvcFailed, err)
	}
	if s.saveClient && len(s.clientData) > 0 {
		if err := saveEncryptedFile(s.clientData, DefaultClientFile, saveClientFailed); err != nil {
			return nil, err
		}
	}
	return service, nil
}

func (s *svc) GetAnalyticsService() (*youtubeanalytics.Service, error) {
	client, err := s.refreshClient()
	if err != nil {
		return nil, err
	}
	service, err := youtubeanalytics.NewService(s.ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", createAnalyticsSvcFailed, err)
	}
	if s.saveClient && len(s.clientData) > 0 {
		if err := saveEncryptedFile(s.clientData, DefaultClientFile, saveClientFailed); err != nil {
			return nil, err
		}
	}
	return service, nil
}

func (s *svc) refreshClient() (*http.Client, error) {
	if !s.forceLogin && s.token.Valid() {
		if s.oauthConfig != nil {
			return s.oauthConfig.Client(s.ctx, s.token), nil
		}
		return oauth2.NewClient(s.ctx, oauth2.StaticTokenSource(s.token)), nil
	}

	if s.clientErr != nil {
		slog.Error(s.clientErr.Error(), "hint", authHint)
		return nil, s.clientErr
	}
	if s.oauthConfig == nil {
		return nil, fmt.Errorf("%s: missing client secret", parseClientFailed)
	}

	var newToken *oauth2.Token
	err := s.tokenErr
	if !s.forceLogin && s.token != nil {
		newToken, err = s.oauthConfig.TokenSource(s.ctx, s.token).Token()
	}
	if newToken == nil {
		if !s.interactive {
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrAuthRequired, err)
			}
			return nil, ErrAuthRequired
		}
		newToken, err = s.newToken()
		if err != nil {
			return nil, err
		}
	}

	s.token = newToken
	if data, err := json.Marshal(s.token); err != nil {
		slog.Warn(saveTokenFailed, "error", err)
	} else if err := saveEncryptedFile(data, DefaultTokenFile, saveTokenFailed); err != nil {
		slog.Warn(saveTokenFailed, "error", err)
	}
	return s.oauthConfig.Client(s.ctx, s.token), nil
}

func (s *svc) newToken() (*oauth2.Token, error) {
	if s.state == "" {
		state, err := utils.RandomStage()
		if err != nil {
			return nil, err
		}
		s.state = state
	}
	verifier := oauth2.GenerateVerifier()
	authURL := s.oauthConfig.AuthCodeURL(
		s.state,
		oauth2.ApprovalForce,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)
	return s.getTokenFromWeb(authURL, verifier)
}

func (s *svc) startWebServer(redirectURL string) (chan string, func() error, error) {
	u, err := url.Parse(redirectURL)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", parseUrlFailed, err)
	}

	listener, err := net.Listen("tcp", u.Host)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", listenFailed, err)
	}

	codeCh := make(chan string, 1)
	go func() {
		_ = http.Serve(
			listener, http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/" {
						http.NotFound(w, r)
						return
					}
					state := r.FormValue("state")
					if state != s.state {
						slog.Error(stateMatchFailed)
						http.Error(w, stateMatchFailed, http.StatusBadRequest)
						return
					}
					code := r.FormValue("code")
					select {
					case codeCh <- code:
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						_, _ = w.Write(authorizedPage)
						_ = listener.Close()
					default:
						http.Error(
							w, "authorization code already received",
							http.StatusConflict,
						)
					}
				},
			),
		)
	}()

	return codeCh, listener.Close, nil
}

func (s *svc) waitForCode(codeCh <-chan string) (string, error) {
	select {
	case code := <-codeCh:
		return code, nil
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	case <-time.After(s.timeout):
		return "", fmt.Errorf(authTimeout, s.timeout)
	}
}

func (s *svc) getCodeFromPrompt(authURL string, redirectURL string) (code string, err error) {
	_, _ = fmt.Fprintf(s.out, openBrowserHint, authURL)
	_, _ = fmt.Fprintf(s.out, manualInputHint, redirectURL)
	scanner := bufio.NewScanner(s.in)
	if !scanner.Scan() {
		if scanErr := scanner.Err(); scanErr != nil {
			return "", fmt.Errorf("%s: %w", readPromptFailed, scanErr)
		}
		return "", fmt.Errorf("%s: empty input", readPromptFailed)
	}
	return parseAuthInput(scanner.Text(), s.state)
}

func parseAuthInput(raw string, expectedState string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%s: empty input", readPromptFailed)
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "", fmt.Errorf("%s: expected full redirect URL", parseUrlFailed)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", parseUrlFailed, err)
	}
	q := u.Query()
	if expectedState != "" && q.Get("state") != expectedState {
		return "", errors.New(stateMatchFailed)
	}
	code := q.Get("code")
	if code == "" {
		return "", fmt.Errorf("%s: redirect URL missing code parameter", readPromptFailed)
	}
	return code, nil
}

func (s *svc) getTokenFromWeb(authURL, verifier string) (*oauth2.Token, error) {
	codeCh, closeServer, err := s.startWebServer(s.oauthConfig.RedirectURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = closeServer() }()

	if s.onAuthURL != nil {
		s.onAuthURL(authURL)
	}

	var code string
	tryBrowser := s.browser && (s.openURLFunc != nil || !utils.IsRemoteOrHeadless())
	if tryBrowser {
		if err := s.openURL(authURL); err == nil {
			_, _ = fmt.Fprintf(s.out, browserOpenedHint, authURL)
			code, err = s.waitForCode(codeCh)
			if err != nil {
				return nil, err
			}
		}
	}

	if code == "" {
		code, err = s.waitForManualOrCallback(codeCh, authURL, s.oauthConfig.RedirectURL)
		if err != nil {
			return nil, err
		}
	}

	slog.Debug("Authorization code received")
	token, err := s.oauthConfig.Exchange(
		s.ctx, code, oauth2.VerifierOption(verifier),
	)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", exchangeFailed, err)
	}

	return token, nil
}

func (s *svc) waitForManualOrCallback(
	codeCh <-chan string, authURL string, redirectURL string,
) (string, error) {
	if s.codeProvider == nil && s.in == nil {
		return s.waitForCode(codeCh)
	}

	type manualResult struct {
		code string
		err  error
	}
	manualCh := make(chan manualResult, 1)
	go func() {
		var code string
		var err error
		if s.codeProvider != nil {
			code, err = s.codeProvider(s.ctx, authURL, redirectURL)
			if err == nil {
				code, err = parseAuthInput(code, s.state)
			}
		} else {
			code, err = s.getCodeFromPrompt(authURL, redirectURL)
		}
		manualCh <- manualResult{code: code, err: err}
	}()

	select {
	case code := <-codeCh:
		return code, nil
	case res := <-manualCh:
		return res.code, res.err
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	case <-time.After(s.timeout):
		return "", fmt.Errorf(authTimeout, s.timeout)
	}
}

func saveEncryptedFile(data []byte, fname, errMsg string) error {
	target := filepath.Join(utils.ConfigDir(), fname)
	if err := utils.WriteEncryptedFile(target, data, 0o600); err != nil {
		return fmt.Errorf("%s (%s): %w", errMsg, target, err)
	}
	slog.Debug("Saved encrypted file", "file", target)
	return nil
}

func (s *svc) Status() (*Status, error) {
	st := &Status{
		Client:          s.clientMeta.display(),
		ClientEncrypted: s.clientMeta.encrypted,
		Token:           s.tokenMeta.display(),
		TokenEncrypted:  s.tokenMeta.encrypted,
	}
	if s.oauthConfig != nil {
		st.ClientID = s.oauthConfig.ClientID
	}
	if s.clientErr != nil && s.clientMeta.source != "missing" {
		st.ClientError = s.clientErr.Error()
	}
	if s.tokenErr != nil {
		st.TokenError = s.tokenErr.Error()
	}

	var activeToken *oauth2.Token
	switch {
	case s.tokenErr != nil:
		st.Status = "invalid"
	case s.token == nil:
		st.Status = "missing"
	case s.token.AccessToken == "" && s.token.RefreshToken == "":
		st.Status = "invalid"
	case s.token.Valid():
		st.Status = "valid"
		activeToken = s.token
	case s.token.RefreshToken != "":
		st.Status = "expired (refreshable)"
		if s.oauthConfig != nil {
			if refreshed, err := s.oauthConfig.TokenSource(s.ctx, s.token).Token(); err == nil &&
				refreshed != nil && refreshed.AccessToken != "" {
				activeToken = refreshed
			}
		}
	default:
		st.Status = "expired"
	}

	if s.token != nil && !s.token.Expiry.IsZero() {
		st.Expiry = new(s.token.Expiry)
	}

	if activeToken != nil {
		if info, err := fetchTokenInfo(s.ctx, activeToken.AccessToken); err != nil {
			slog.Debug("failed to inspect tokeninfo", "error", err)
		} else {
			st.Scopes = formatScopes(strings.Fields(info.Scope))
		}
	}

	return st, nil
}

// Logout revokes the current token (best-effort) and deletes stored token files.
func (s *svc) Logout() error {
	var tokenRevoked bool
	if s.token != nil {
		if tok := cmp.Or(s.token.RefreshToken, s.token.AccessToken); tok != "" {
			if err := s.revokeToken(tok); err != nil {
				slog.Warn("failed to revoke token", "error", err)
			} else {
				tokenRevoked = true
			}
		}
	} else if s.tokenErr != nil && s.tokenMeta.source == "file" {
		slog.Warn("skipped token revocation", "error", s.tokenErr)
	}

	candidates := []string{filepath.Join(utils.ConfigDir(), DefaultTokenFile)}
	if s.tokenMeta.source == "file" && s.tokenMeta.path != "" {
		candidates = append(candidates, s.tokenMeta.path)
	}

	var errs error
	var removedFiles []string
	for _, path := range candidates {
		if err := os.Remove(path); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				errs = errors.Join(errs, err)
			}
			continue
		}
		removedFiles = append(removedFiles, path)
	}

	_, _ = fmt.Fprintf(
		s.out, "Token revoked: %t\nRemoved files: %s\n",
		tokenRevoked, cmp.Or(strings.Join(removedFiles, ", "), "none"),
	)

	return errs
}

func (s *svc) revokeToken(tok string) error {
	form := url.Values{"token": {tok}}
	req, err := http.NewRequestWithContext(
		s.ctx, http.MethodPost, revokeURL,
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return fmt.Errorf("create revoke request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := oauth2.NewClient(s.ctx, nil).Do(req)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("revoke token: status %d", resp.StatusCode)
	}
	return nil
}
