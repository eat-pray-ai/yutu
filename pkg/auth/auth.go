// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bufio"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
)

const (
	createSvcFailed    = "failed to create YouTube service"
	parseUrlFailed     = "failed to parse redirect URL"
	stateMatchFailed   = "state doesn't match, possible CSRF attack"
	readPromptFailed   = "failed to read prompt"
	exchangeFailed     = "failed to exchange token"
	listenFailed       = "failed to start web server"
	cacheCredFailed    = "failed to cache client secret"
	cacheTokenFailed   = "failed to cache token"
	parseTokenFailed   = "failed to parse token"
	refreshTokenFailed = "failed to refresh token, please re-authenticate"
	parseSecretFailed  = "failed to parse client secret"
	authTimeout        = "authorization timed out after %s"

	browserOpenedHint = "Your browser has been opened to an authorization URL. yutu will resume once authorization has been provided.\n%s\n"
	openBrowserHint   = "It seems that your browser is not open. Go to the following link in your browser:\n%s\n"
	manualInputHint   = "\nPaste the full redirect URL (e.g. '%s/?state=...&code=...') below:\n"
)

var ErrAuthRequired = errors.New("interactive authentication required")

// authorizedPage is shown in the browser once the OAuth redirect is received.
// It must stay self-contained: the loopback server closes right after serving it.
//
//go:embed authorized.html
var authorizedPage []byte

// Scopes is the set of YouTube OAuth scopes required by yutu.
var Scopes = []string{
	youtube.YoutubeScope,
	youtube.YoutubeForceSslScope,
	youtube.YoutubeChannelMembershipsCreatorScope,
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
	if s.saveCred && s.Credential != "" {
		if err := s.saveCredential(); err != nil {
			return nil, err
		}
	}
	s.service = service

	return s.service, nil
}

func (s *svc) refreshClient() (client *http.Client, err error) {
	if s.accessToken != "" {
		ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: s.accessToken})
		return oauth2.NewClient(s.ctx, ts), nil
	}

	authedToken := &oauth2.Token{}
	tokenErr := json.Unmarshal([]byte(s.CacheToken), authedToken)
	if tokenErr == nil && authedToken.Valid() {
		if s.initErr != nil || s.Credential == "" {
			return oauth2.NewClient(s.ctx, oauth2.StaticTokenSource(authedToken)), nil
		}
		oauthConfig, err := s.getOauthConfig()
		if err != nil {
			return nil, err
		}
		return oauthConfig.Client(s.ctx, authedToken), nil
	}

	if s.initErr != nil {
		slog.Error(s.initErr.Error(), "hint", authHint)
		return nil, s.initErr
	}
	oauthConfig, err := s.getOauthConfig()
	if err != nil {
		return nil, err
	}
	if tokenErr != nil {
		if s.nonInteractive {
			if s.CacheToken == "" {
				return nil, ErrAuthRequired
			}
			return nil, fmt.Errorf("%w: %w", ErrAuthRequired, tokenErr)
		}
		client, authedToken, err = s.newClient(oauthConfig)
		if err != nil {
			return nil, err
		}
		if s.tokenFile != "" {
			if err := s.saveToken(authedToken); err != nil {
				return nil, err
			}
		}
		return client, nil
	}

	tokenSource := oauthConfig.TokenSource(s.ctx, authedToken)
	authedToken, err = tokenSource.Token()
	if err != nil && s.nonInteractive {
		return nil, fmt.Errorf("%w: %w", ErrAuthRequired, err)
	}
	if err != nil && s.tokenFile != "" {
		client, authedToken, err = s.newClient(oauthConfig)
		if err != nil {
			return nil, err
		}
		if err := s.saveToken(authedToken); err != nil {
			return nil, err
		}
		return client, nil
	} else if err != nil {
		return nil, fmt.Errorf("%s: %w", refreshTokenFailed, err)
	}

	if authedToken != nil && s.tokenFile != "" {
		if err := s.saveToken(authedToken); err != nil {
			return nil, err
		}
	}
	return oauthConfig.Client(s.ctx, authedToken), nil
}

func (s *svc) newClient(config *oauth2.Config) (
	client *http.Client, token *oauth2.Token, err error,
) {
	verifier := oauth2.GenerateVerifier()
	authURL := config.AuthCodeURL(
		s.state,
		oauth2.ApprovalForce,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)
	token, err = s.getTokenFromWeb(config, authURL, verifier)
	if err != nil {
		return nil, nil, err
	}
	client = config.Client(s.ctx, token)

	return client, token, nil
}

func (s *svc) getOauthConfig() (*oauth2.Config, error) {
	oauthConfig, err := google.ConfigFromJSON([]byte(s.Credential), Scopes...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", parseSecretFailed, err)
	}

	if s.redirectURL != "" {
		oauthConfig.RedirectURL = s.redirectURL
	}

	return oauthConfig, nil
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

func (s *svc) getTokenFromWeb(
	config *oauth2.Config, authURL string, verifier string,
) (*oauth2.Token, error) {
	codeCh, closeServer, err := s.startWebServer(config.RedirectURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = closeServer() }()

	if s.onAuthURL != nil {
		s.onAuthURL(authURL)
	}

	var code string
	tryBrowser := !s.noBrowser && (s.openURLFunc != nil || !utils.IsRemoteOrHeadless())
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
		code, err = s.waitForManualOrCallback(codeCh, authURL, config.RedirectURL)
		if err != nil {
			return nil, err
		}
	}

	slog.Debug("Authorization code received")
	token, err := config.Exchange(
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

func (s *svc) saveCredential() error {
	target := filepath.Join(utils.ConfigDir(), DefaultCredentialFile)
	if err := utils.WriteEncryptedFile(target, []byte(s.Credential), 0o600); err != nil {
		slog.Error(cacheCredFailed, "file", target, "error", err)
		return fmt.Errorf("%s: %w", cacheCredFailed, err)
	}
	slog.Debug("Credential cached to file", "file", target)
	return nil
}

func (s *svc) saveToken(token *oauth2.Token) error {
	data, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("%s: %w", cacheTokenFailed, err)
	}
	target := filepath.Join(utils.ConfigDir(), DefaultTokenFile)
	if err := utils.WriteEncryptedFile(target, data, 0o600); err != nil {
		slog.Error(cacheTokenFailed, "file", target, "error", err)
		return fmt.Errorf("%s: %w", cacheTokenFailed, err)
	}
	slog.Debug("Token cached to file", "file", target)
	return nil
}
