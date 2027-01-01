// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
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
	"google.golang.org/api/youtubeanalytics/v2"
)

const (
	DefaultClientFile  = "client_secret.json"
	DefaultTokenFile   = "youtube.token.json"
	DefaultRedirectURL = "http://localhost:8216"

	ClientUsage = "Path to client secret file, or Base64 encoded string, or JSON string (env: YUTU_CLIENT)"
	TokenUsage  = "Path to token file, Base64, JSON, or access token (env: YUTU_TOKEN)"
	authHint    = "Run `yutu auth setup` or see https://github.com/eat-pray-ai/yutu#prerequisites"

	readTokenFailed        = "read token"
	readClientFailed       = "read client secret"
	defaultCallbackTimeout = 2 * time.Minute
)

type sourceMeta struct {
	source    string
	path      string
	encrypted bool
}

func (m sourceMeta) display() string {
	if m.source == "file" && m.path != "" {
		return m.path
	}
	return cmp.Or(m.source, "missing")
}

type svc struct {
	oauthConfig  *oauth2.Config
	clientData   []byte
	clientErr    error
	clientMeta   sourceMeta
	token        *oauth2.Token
	tokenErr     error
	tokenMeta    sourceMeta
	scopes       []string
	timeout      time.Duration
	in           io.Reader
	out          io.Writer
	errOut       io.Writer
	openURLFunc  func(string) error
	onAuthURL    func(string)
	codeProvider func(ctx context.Context, authURL, redirectURL string) (string, error)
	browser      bool
	interactive  bool
	saveClient   bool
	forceLogin   bool
	project      string
	projectQuery string
	dryRun       bool
	gcloudBin    string
	runCmd       func(args ...string) ([]byte, error)
	ctx          context.Context
	state        string
	scanner      *bufio.Scanner
}

type Svc interface {
	GetService() (*youtube.Service, error)
	GetAnalyticsService() (*youtubeanalytics.Service, error)
	Status() (*Status, error)
	Logout() error
	Setup() error
}

type Option func(*svc)

func NewY2BService(opts ...Option) Svc {
	s := &svc{
		ctx:         context.Background(),
		scopes:      DefaultScopes,
		timeout:     defaultCallbackTimeout,
		in:          os.Stdin,
		out:         os.Stdout,
		errOut:      os.Stderr,
		browser:     true,
		interactive: true,
		gcloudBin:   "gcloud",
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

func WithCallbackTimeout(timeout time.Duration) Option {
	return func(s *svc) {
		s.timeout = timeout
	}
}

func WithIO(in io.Reader, out io.Writer) Option {
	return func(s *svc) {
		s.in = in
		s.out = cmp.Or(out, io.Discard)
	}
}

func WithErrOut(errOut io.Writer) Option {
	return func(s *svc) {
		s.errOut = cmp.Or(errOut, io.Discard)
	}
}

func WithProject(project string) Option {
	return func(s *svc) {
		s.project = strings.TrimSpace(project)
		s.projectQuery = ""
		if s.project != "" {
			s.projectQuery = "?project=" + url.QueryEscape(s.project)
		}
	}
}

func WithDryRun(dryRun bool) Option {
	return func(s *svc) {
		s.dryRun = dryRun
	}
}

func WithGCloud(bin string) Option {
	return func(s *svc) {
		if trimmed := strings.TrimSpace(bin); trimmed != "" {
			s.gcloudBin = trimmed
		}
	}
}

func withRunCmd(fn func(args ...string) ([]byte, error)) Option {
	return func(s *svc) {
		s.runCmd = fn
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

func WithSaveOAuthClient(save bool) Option {
	return func(s *svc) {
		s.saveClient = save
	}
}

func WithScopes(scopes []string) Option {
	return func(s *svc) {
		if len(scopes) == 0 {
			scopes = DefaultScopes
		}
		s.scopes = scopes
		if s.oauthConfig != nil {
			s.oauthConfig.Scopes = scopes
		}
	}
}

func WithForceLogin(force bool) Option {
	return func(s *svc) {
		s.forceLogin = force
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

type authInput struct {
	content   string
	source    string
	path      string
	encrypted bool
}

func readAuthFile(path string, fsys fs.FS) (authInput, error) {
	absPath, relPath := utils.ResolveFSPath(*pkg.RootDir, path)
	in := authInput{source: "file", path: absPath}

	if fsys == nil || !fs.ValidPath(relPath) {
		fsys = os.DirFS(filepath.Dir(absPath))
		relPath = filepath.Base(absPath)
	}
	info, err := fs.Stat(fsys, relPath)
	if err != nil || info.IsDir() {
		return in, fs.ErrNotExist
	}
	data, err := fs.ReadFile(fsys, relPath)
	if err != nil {
		return in, err
	}
	in.encrypted = utils.IsEncrypted(data)
	data, err = utils.Decrypt(data)
	in.content = string(data)
	return in, err
}

func loadAuthInput(explicit, defaultFile string, fromEnv bool, fsys fs.FS) (authInput, error) {
	if explicit != "" {
		in, readErr := readAuthFile(explicit, fsys)
		if !errors.Is(readErr, fs.ErrNotExist) {
			return in, readErr
		}
		if strings.HasSuffix(explicit, ".json") {
			return authInput{source: "missing", path: in.path}, os.ErrNotExist
		}
		src := "inline"
		if fromEnv {
			src = "env"
		}
		decoded, decodeErr := utils.DecodeInlineJSON(explicit)
		if decodeErr == nil {
			return authInput{content: decoded, source: src}, nil
		}
		return authInput{source: src}, decodeErr
	}

	cfgPath := filepath.Join(utils.ConfigDir(), defaultFile)
	if in, readErr := readAuthFile(cfgPath, fsys); !errors.Is(readErr, fs.ErrNotExist) {
		return in, readErr
	}
	return authInput{source: "missing"}, os.ErrNotExist
}

func WithOAuthClient(client string, fsys fs.FS) Option {
	return func(s *svc) {
		fromEnv := client == "" && os.Getenv("YUTU_CLIENT") != ""
		explicit := cmp.Or(client, os.Getenv("YUTU_CLIENT"))
		in, err := loadAuthInput(explicit, DefaultClientFile, fromEnv, fsys)
		s.clientMeta = sourceMeta{
			source:    in.source,
			path:      cmp.Or(in.path, filepath.Join(utils.ConfigDir(), DefaultClientFile)),
			encrypted: in.encrypted,
		}
		if err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist) && explicit == "":
				s.clientErr = fmt.Errorf(
					"%s: %s not found in %s",
					readClientFailed, DefaultClientFile, utils.ConfigDir(),
				)
			case in.path != "":
				s.clientErr = fmt.Errorf("%s: %w", readClientFailed, err)
			default:
				s.clientErr = fmt.Errorf("%s: %w", parseClientFailed, err)
			}
			return
		}
		cfg, err := google.ConfigFromJSON([]byte(in.content), s.scopes...)
		if err != nil {
			s.clientErr = fmt.Errorf("%s: %w", parseClientFailed, err)
			return
		}
		if u, err := url.Parse(cfg.RedirectURL); err != nil || u.Port() == "" {
			cfg.RedirectURL = DefaultRedirectURL
		}
		s.oauthConfig = cfg
		s.clientData = []byte(in.content)
		s.clientErr = nil
	}
}

func WithToken(token string, fsys fs.FS) Option {
	return func(s *svc) {
		fromEnv := token == "" && os.Getenv("YUTU_TOKEN") != ""
		explicit := cmp.Or(token, os.Getenv("YUTU_TOKEN"))
		in, err := loadAuthInput(explicit, DefaultTokenFile, fromEnv, fsys)
		s.tokenMeta = sourceMeta{
			source:    in.source,
			path:      in.path,
			encrypted: in.encrypted,
		}
		if err == nil {
			var tok oauth2.Token
			if unmarshalErr := json.Unmarshal([]byte(in.content), &tok); unmarshalErr != nil {
				s.tokenErr = unmarshalErr
				slog.Warn(parseTokenFailed, "error", unmarshalErr)
				return
			}
			s.token = &tok
			s.tokenErr = nil
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if in.path != "" {
			s.tokenErr = err
			slog.Warn(readTokenFailed, "path", in.path, "error", err)
			return
		}
		if tok := strings.TrimSpace(explicit); tok != "" && !strings.HasPrefix(tok, "{") {
			s.token = &oauth2.Token{AccessToken: tok}
			s.tokenMeta.source = "access_token"
			return
		}
		s.tokenErr = err
		slog.Warn(parseTokenFailed, "token", explicit, "error", err)
	}
}
