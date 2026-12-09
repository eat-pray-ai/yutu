// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"google.golang.org/api/youtube/v3"
)

const (
	DefaultCredentialFile = "client_secret.json"
	DefaultTokenFile      = "youtube.token.json"

	authHint = "Please configure client secret as described in https://github.com/eat-pray-ai/yutu#prerequisites"

	readTokenFailed        = "failed to read token"
	readSecretFailed       = "failed to read client secret"
	defaultCallbackTimeout = 2 * time.Minute
)

type svc struct {
	Credential     string `yaml:"credential" json:"credential"`
	CacheToken     string `yaml:"cache_token" json:"cache_token"`
	accessToken    string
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
	saveCred       bool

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

func WithSaveCredential(save bool) Option {
	return func(s *svc) {
		s.saveCred = save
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

func tryReadFile(path string, fsys fs.FS) (data []byte, absPath string, found bool, err error) {
	absPath, relPath := utils.ResolveFSPath(*pkg.RootDir, path)
	if fsys != nil && fs.ValidPath(relPath) {
		info, statErr := fs.Stat(fsys, relPath)
		if statErr != nil || info.IsDir() {
			return nil, absPath, false, nil
		}
		data, err = fs.ReadFile(fsys, relPath)
	} else {
		info, statErr := os.Stat(absPath)
		if statErr != nil || info.IsDir() {
			return nil, absPath, false, nil
		}
		data, err = os.ReadFile(absPath)
	}
	if err == nil && utils.IsEncrypted(data) {
		data, err = utils.Decrypt(data)
	}
	return data, absPath, true, err
}

func loadAuthInput(explicit, defaultFile string, fsys fs.FS) (content, filePath string, err error) {
	if explicit != "" {
		data, absPath, found, readErr := tryReadFile(explicit, fsys)
		if found {
			return string(data), absPath, readErr
		}
		if strings.HasSuffix(explicit, ".json") {
			return "", absPath, os.ErrNotExist
		}
		decoded, decodeErr := utils.DecodeInlineJSON(explicit)
		if decodeErr == nil {
			return decoded, "", nil
		}
		return "", "", decodeErr
	}

	cfgPath := filepath.Join(utils.ConfigDir(), defaultFile)
	for _, candidate := range []string{cfgPath, defaultFile} {
		if data, absPath, found, readErr := tryReadFile(candidate, fsys); found {
			return string(data), absPath, readErr
		}
	}
	return "", cfgPath, os.ErrNotExist
}

func WithCredential(cred string, fsys fs.FS) Option {
	return func(s *svc) {
		explicit := cmp.Or(cred, os.Getenv("YUTU_CREDENTIAL"))
		content, filePath, err := loadAuthInput(explicit, DefaultCredentialFile, fsys)
		if filePath != "" && !errors.Is(err, os.ErrNotExist) {
			s.credFile = filePath
		}
		if err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist) && explicit == "":
				s.initErr = fmt.Errorf(
					"%s: %s not found in %s or current directory",
					readSecretFailed, DefaultCredentialFile, utils.ConfigDir(),
				)
			case filePath != "":
				s.initErr = fmt.Errorf("%s: %w", readSecretFailed, err)
			default:
				s.initErr = fmt.Errorf("%s: %w", parseSecretFailed, err)
			}
			return
		}
		s.Credential = content
	}
}

func WithCacheToken(token string, fsys fs.FS) Option {
	return func(s *svc) {
		explicit := cmp.Or(token, os.Getenv("YUTU_CACHE_TOKEN"))
		content, filePath, err := loadAuthInput(explicit, DefaultTokenFile, fsys)
		s.tokenFile = filePath
		if err == nil {
			s.CacheToken = content
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if filePath != "" {
			slog.Warn(readTokenFailed, "path", filePath, "error", err)
			return
		}
		if tok := strings.TrimSpace(explicit); tok != "" && !strings.HasPrefix(tok, "{") {
			s.accessToken = tok
			return
		}
		slog.Warn(parseTokenFailed, "token", explicit, "error", err)
	}
}
