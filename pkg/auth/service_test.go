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

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	credFile  = "client_secret.json"
	tokenFile = "youtube.token.json"
	tokenJSON = `{"access_token":"test"}`
)

func TestNewY2BService(t *testing.T) {
	credential := validCredentialJSON("http://localhost")
	credB64 := base64.StdEncoding.EncodeToString([]byte(credential))
	tokenB64 := base64.StdEncoding.EncodeToString([]byte(tokenJSON))
	wantOAuthCfg, err := google.ConfigFromJSON([]byte(credential), DefaultScopes...)
	if err != nil {
		t.Fatalf("ConfigFromJSON() error = %v", err)
	}
	wantOAuthCfg.RedirectURL = DefaultRedirectURL
	wantToken := &oauth2.Token{AccessToken: "test"}

	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	absCred := filepath.Join(rootDir, credFile)
	absToken := filepath.Join(rootDir, tokenFile)
	mockFS := fstest.MapFS{
		rootDir:   &fstest.MapFile{Mode: fs.ModeDir},
		credFile:  &fstest.MapFile{Data: []byte(credential)},
		tokenFile: &fstest.MapFile{Data: []byte(tokenJSON)},
	}
	reader := strings.NewReader("in")
	writer := &bytes.Buffer{}

	wantSvc := func(credMeta, tokenMeta sourceMeta) *svc {
		return &svc{
			oauthConfig: wantOAuthCfg,
			credData:    []byte(credential),
			credMeta:    credMeta,
			token:       wantToken,
			tokenMeta:   tokenMeta,
			scopes:      DefaultScopes,
			timeout:     defaultCallbackTimeout,
			browser:     true,
			interactive: true,
			ctx:         t.Context(),
			in:          reader,
			out:         writer,
		}
	}

	tests := []struct {
		name string
		opts []Option
		want *svc
	}{
		{
			name: "with all options - json",
			opts: []Option{
				WithContext(t.Context()),
				WithCredential(credential, mockFS),
				WithToken(tokenJSON, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(sourceMeta{source: "inline"}, sourceMeta{source: "inline"}),
		},
		{
			name: "with all options - Base64",
			opts: []Option{
				WithContext(t.Context()),
				WithCredential(credB64, mockFS),
				WithToken(tokenB64, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(sourceMeta{source: "inline"}, sourceMeta{source: "inline"}),
		},
		{
			name: "with all options - file",
			opts: []Option{
				WithContext(t.Context()),
				WithCredential(absCred, mockFS),
				WithToken(absToken, mockFS),
				WithIO(reader, writer),
			},
			want: wantSvc(
				sourceMeta{source: "file", path: absCred},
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
				ctx:         t.Context(),
				in:          os.Stdin,
				out:         os.Stdout,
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
