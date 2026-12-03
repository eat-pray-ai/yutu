// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"google.golang.org/api/youtube/v3"
)

const (
	authHint = "Please configure client secret as described in https://github.com/eat-pray-ai/yutu#prerequisites"

	readTokenFailed        = "failed to read token"
	readSecretFailed       = "failed to read client secret"
	defaultCallbackTimeout = 2 * time.Minute
)

type svc struct {
	Credential     string `yaml:"credential" json:"credential"`
	CacheToken     string `yaml:"cache_token" json:"cache_token"`
	credFile       string
	tokenFile      string
	redirectURL    string
	timeout        time.Duration
	initErr        error
	in             io.Reader
	out            io.Writer
	openURLFunc    func(string) error
	onAuthURL      func(string)
	codeProvider   func(ctx context.Context, authURL, redirectURL string) (string, error)
	noBrowser      bool
	nonInteractive bool

	service *youtube.Service
	ctx     context.Context
	state   string
}

type Svc interface {
	GetService() (*youtube.Service, error)
}

type Option func(*svc)

func NewY2BService(opts ...Option) Svc {
	s := &svc{}
	s.ctx = context.Background()
	s.credFile = "client_secret.json"
	s.timeout = defaultCallbackTimeout
	state, err := utils.RandomStage()
	if err != nil {
		s.initErr = err
	} else {
		s.state = state
	}
	s.in = os.Stdin
	s.out = os.Stdout

	for _, opt := range opts {
		opt(s)
	}
	return s
}

func WithContext(ctx context.Context) Option {
	return func(s *svc) {
		s.ctx = ctx
	}
}

func WithRedirectURL(url string) Option {
	return func(s *svc) {
		s.redirectURL = url
	}
}

func WithCallbackTimeout(timeout time.Duration) Option {
	return func(s *svc) {
		s.timeout = timeout
	}
}

func WithIO(in io.Reader, out io.Writer) Option {
	return func(s *svc) {
		s.in = in
		if out == nil {
			out = io.Discard
		}
		s.out = out
	}
}

func WithNoBrowser(noBrowser bool) Option {
	return func(s *svc) {
		s.noBrowser = noBrowser
	}
}

func WithNonInteractive(nonInteractive bool) Option {
	return func(s *svc) {
		s.nonInteractive = nonInteractive
	}
}

func WithOpenURL(fn func(string) error) Option {
	return func(s *svc) {
		s.openURLFunc = fn
	}
}

func WithOnAuthURL(fn func(authURL string)) Option {
	return func(s *svc) {
		s.onAuthURL = fn
	}
}

func WithCodeProvider(
	fn func(ctx context.Context, authURL, redirectURL string) (string, error),
) Option {
	return func(s *svc) {
		s.codeProvider = fn
	}
}

func (s *svc) openURL(url string) (err error) {
	if s.openURLFunc != nil {
		return s.openURLFunc(url)
	}

	switch runtime.GOOS {
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = fmt.Errorf("cannot open URL %s on this platform", url)
	}

	return err
}

func WithCredential(cred string, fsys fs.FS) Option {
	return func(s *svc) {
		cred = cmp.Or(cred, os.Getenv("YUTU_CREDENTIAL"), s.credFile)
		absCred, relCred := utils.ResolveFSPath(*pkg.RootDir, cred)
		if _, err := fs.Stat(fsys, relCred); err == nil {
			s.credFile = absCred
			credBytes, err := fs.ReadFile(fsys, relCred)
			if err != nil {
				s.initErr = fmt.Errorf("%s: %w", readSecretFailed, err)
				slog.Error(
					readSecretFailed, "hint", authHint, "path", absCred, "error", err,
				)
			}
			s.Credential = string(credBytes)
			return
		}

		decoded, err := utils.DecodeInlineJSON(cred)
		if err != nil {
			s.initErr = fmt.Errorf("%s: %w", parseSecretFailed, err)
			slog.Error(parseSecretFailed, "hint", authHint, "error", err)
			return
		}
		s.Credential = decoded
	}
}

func WithCacheToken(token string, fsys fs.FS) Option {
	return func(s *svc) {
		token = cmp.Or(token, os.Getenv("YUTU_CACHE_TOKEN"), "youtube.token.json")
		absToken, relToken := utils.ResolveFSPath(*pkg.RootDir, token)
		if _, err := fs.Stat(fsys, relToken); err == nil {
			tokenBytes, err := fs.ReadFile(fsys, relToken)
			if err != nil {
				slog.Warn(readTokenFailed, "path", absToken, "error", err)
			}
			s.tokenFile = relToken
			s.CacheToken = string(tokenBytes)
			return
		} else if os.IsNotExist(err) && strings.HasSuffix(token, ".json") {
			s.tokenFile = relToken
			return
		}

		decoded, err := utils.DecodeInlineJSON(token)
		if err != nil {
			slog.Warn(parseTokenFailed, "token", token, "error", err)
			return
		}
		s.CacheToken = decoded
	}
}
