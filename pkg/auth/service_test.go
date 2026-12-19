// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"encoding/base64"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/eat-pray-ai/yutu/pkg/utils"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	clientFile = "client_secret.json"
	tokenFile  = "youtube.token.json"
	tokenJSON  = `{"access_token":"test"}`
)

func TestNewY2BService(t *testing.T) {
	client := validClientJSON("http://localhost")
	clientB64 := base64.StdEncoding.EncodeToString([]byte(client))
	tokenB64 := base64.StdEncoding.EncodeToString([]byte(tokenJSON))
	wantOAuthCfg, err := google.ConfigFromJSON([]byte(client), DefaultScopes...)
	if err != nil {
		t.Fatalf("ConfigFromJSON() error = %v", err)
	}
	wantOAuthCfg.RedirectURL = DefaultRedirectURL
	wantToken := &oauth2.Token{AccessToken: "test"}

	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	absClient := filepath.Join(rootDir, clientFile)
	absToken := filepath.Join(rootDir, tokenFile)
	mockFS := fstest.MapFS{
		rootDir:    &fstest.MapFile{Mode: fs.ModeDir},
		clientFile: &fstest.MapFile{Data: []byte(client)},
		tokenFile:  &fstest.MapFile{Data: []byte(tokenJSON)},
	}
	reader := strings.NewReader("in")
	writer := &bytes.Buffer{}

	wantSvc := func(clientMeta, tokenMeta sourceMeta) *svc {
		return &svc{
			oauthConfig: wantOAuthCfg,
			clientData:  []byte(client),
			clientMeta:  clientMeta,
			token:       wantToken,
			tokenMeta:   tokenMeta,
			scopes:      DefaultScopes,
			timeout:     defaultCallbackTimeout,
			browser:     true,
			interactive: true,
			gcloudBin:   "gcloud",
			ctx:         t.Context(),
			in:          reader,
			out:         writer,
			errOut:      os.Stderr,
		}
	}

	defaultClientPath := filepath.Join(utils.ConfigDir(), DefaultClientFile)

	tests := []struct {
		name string
		opts []Option
		want *svc
	}{
		{
			name: "with all options - json",
			opts: []Option{
				WithContext(t.Context()),
				WithOAuthClient(client, mockFS),
				WithToken(tokenJSON, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(sourceMeta{source: "inline", path: defaultClientPath}, sourceMeta{source: "inline"}),
		},
		{
			name: "with all options - Base64",
			opts: []Option{
				WithContext(t.Context()),
				WithOAuthClient(clientB64, mockFS),
				WithToken(tokenB64, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(sourceMeta{source: "inline", path: defaultClientPath}, sourceMeta{source: "inline"}),
		},
		{
			name: "with all options - file",
			opts: []Option{
				WithContext(t.Context()),
				WithOAuthClient(absClient, mockFS),
				WithToken(absToken, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(
				sourceMeta{source: "file", path: absClient},
				sourceMeta{source: "file", path: absToken},
			),
		},
		{
			name: "with no options",
			opts: []Option{WithContext(t.Context())},
			want: &svc{
				scopes:      DefaultScopes,
				timeout:     defaultCallbackTimeout,
				browser:     true,
				interactive: true,
				gcloudBin:   "gcloud",
				ctx:         t.Context(),
				in:          os.Stdin,
				out:         os.Stdout,
				errOut:      os.Stderr,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewY2BService(tt.opts...).(*svc)
			got.openURLFunc = nil
			got.state = ""
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewY2BService() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
