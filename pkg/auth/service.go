// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"cmp"
	"context"
	"encoding/json/v2"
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
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/youtube/v3"
)

const (
	DefaultCredentialFile = "client_secret.json"
	DefaultTokenFile      = "youtube.token.json"

	authHint = "Please configure client secret as described in https://github.com/eat-pray-ai/yutu#prerequisites"

	readTokenFailed        = "failed to read token"
	readCredFailed         = "failed to read client secret"
	defaultCallbackTimeout = 2 * time.Minute
)

type svc struct {
	oauthConfig  *oauth2.Config
	credData     []byte
	credErr      error
	token        *oauth2.Token
	tokenErr     error
	redirectURL  string
	timeout      time.Duration
	in           io.Reader
	out          io.Writer
	openURLFunc  func(string) error
	onAuthURL    func(string)
	codeProvider func(ctx context.Context, authURL, redirectURL string) (string, error)
	browser      bool
	interactive  bool
	saveCred     bool

	ctx   context.Context
	state string
}

type Svc interface {
	GetService() (*youtube.Service, error)
}

type Option func(*svc)

func NewY2BService(opts ...Option) Svc {
	s := &svc{
		ctx:         context.Background(),
		timeout:     defaultCallbackTimeout,
		in:          os.Stdin,
		out:         os.Stdout,
		browser:     true,
		interactive: true,
	}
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
		if s.oauthConfig != nil && url != "" {
			s.oauthConfig.RedirectURL = url
		}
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

func WithBrowser(browser bool) Option {
	return func(s *svc) {
		s.browser = browser
	}
}

func WithInteractive(interactive bool) Option {
	return func(s *svc) {
		s.interactive = interactive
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

func readAuthFile(path string, fsys fs.FS) (data []byte, absPath string, err error) {
	absPath, relPath := utils.ResolveFSPath(*pkg.RootDir, path)
	if fsys != nil && fs.ValidPath(relPath) {
		info, statErr := fs.Stat(fsys, relPath)
		if statErr != nil || info.IsDir() {
			return nil, absPath, fs.ErrNotExist
		}
		data, err = fs.ReadFile(fsys, relPath)
	} else {
		info, statErr := os.Stat(absPath)
		if statErr != nil || info.IsDir() {
			return nil, absPath, fs.ErrNotExist
		}
		data, err = os.ReadFile(absPath)
	}
	if err != nil {
		return nil, absPath, err
	}
	data, err = utils.Decrypt(data)
	return data, absPath, err
}

func loadAuthInput(explicit, defaultFile string, fsys fs.FS) (content, filePath string, err error) {
	if explicit != "" {
		data, absPath, readErr := readAuthFile(explicit, fsys)
		if !errors.Is(readErr, fs.ErrNotExist) {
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
		if data, absPath, readErr := readAuthFile(candidate, fsys); !errors.Is(readErr, fs.ErrNotExist) {
			return string(data), absPath, readErr
		}
	}
	return "", cfgPath, os.ErrNotExist
}

func WithCredential(cred string, fsys fs.FS) Option {
	return func(s *svc) {
		explicit := cmp.Or(cred, os.Getenv("YUTU_CREDENTIAL"))
		content, filePath, err := loadAuthInput(explicit, DefaultCredentialFile, fsys)
		if err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist) && explicit == "":
				s.credErr = fmt.Errorf(
					"%s: %s not found in %s or current directory",
					readCredFailed, DefaultCredentialFile, utils.ConfigDir(),
				)
			case filePath != "":
				s.credErr = fmt.Errorf("%s: %w", readCredFailed, err)
			default:
				s.credErr = fmt.Errorf("%s: %w", parseCredFailed, err)
			}
			return
		}
		cfg, err := google.ConfigFromJSON([]byte(content), Scopes...)
		if err != nil {
			s.credErr = fmt.Errorf("%s: %w", parseCredFailed, err)
			return
		}
		if s.redirectURL != "" {
			cfg.RedirectURL = s.redirectURL
		}
		s.oauthConfig = cfg
		s.credData = []byte(content)
	}
}

func WithToken(token string, fsys fs.FS) Option {
	return func(s *svc) {
		explicit := cmp.Or(token, os.Getenv("YUTU_TOKEN"))
		content, filePath, err := loadAuthInput(explicit, DefaultTokenFile, fsys)
		if err == nil {
			var token oauth2.Token
			if unmarshalErr := json.Unmarshal([]byte(content), &token); unmarshalErr != nil {
				s.tokenErr = unmarshalErr
				slog.Warn(parseTokenFailed, "error", unmarshalErr)
				return
			}
			s.token = &token
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if filePath != "" {
			s.tokenErr = err
			slog.Warn(readTokenFailed, "path", filePath, "error", err)
			return
		}
		if tok := strings.TrimSpace(explicit); tok != "" && !strings.HasPrefix(tok, "{") {
			s.token = &oauth2.Token{AccessToken: tok}
			return
		}
		s.tokenErr = err
		slog.Warn(parseTokenFailed, "token", explicit, "error", err)
	}
}
