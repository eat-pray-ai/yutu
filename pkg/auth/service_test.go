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

	rootDir, _ := os.Getwd()
	absCred := filepath.Join(rootDir, credFile)
	absToken := filepath.Join(rootDir, tokenFile)
	mockFS := fstest.MapFS{
		rootDir:   &fstest.MapFile{Mode: fs.ModeDir},
		credFile:  &fstest.MapFile{Data: []byte(credential)},
		tokenFile: &fstest.MapFile{Data: []byte(tokenJSON)},
	}
	reader := strings.NewReader("in")
	writer := &bytes.Buffer{}

	type args struct {
		opts []Option
	}

	tests := []struct {
		name string
		args args
		want Svc
	}{
		{
			name: "with all options - json",
			args: args{
				opts: []Option{
					WithContext(t.Context()),
					WithCredential(credential, mockFS),
					WithToken(tokenJSON, mockFS),
					WithIO(reader, writer),
				},
			},
			want: &svc{
				oauthConfig: wantOAuthCfg,
				credData:    []byte(credential),
				credMeta: sourceMeta{
					source: "inline",
				},
				token: wantToken,
				tokenMeta: sourceMeta{
					source: "inline",
				},
				scopes:      DefaultScopes,
				timeout:     defaultCallbackTimeout,
				browser:     true,
				interactive: true,
				ctx:         t.Context(),
				in:          reader,
				out:         writer,
			},
		},
		{
			name: "with all options - Base64",
			args: args{
				opts: []Option{
					WithContext(t.Context()),
					WithCredential(credB64, mockFS),
					WithToken(tokenB64, mockFS),
					WithIO(reader, writer),
				},
			},
			want: &svc{
				oauthConfig: wantOAuthCfg,
				credData:    []byte(credential),
				credMeta: sourceMeta{
					source: "inline",
				},
				token: wantToken,
				tokenMeta: sourceMeta{
					source: "inline",
				},
				scopes:      DefaultScopes,
				timeout:     defaultCallbackTimeout,
				browser:     true,
				interactive: true,
				ctx:         t.Context(),
				in:          reader,
				out:         writer,
			},
		},
		{
			name: "with all options - file",
			args: args{
				opts: []Option{
					WithContext(t.Context()),
					WithCredential(absCred, mockFS),
					WithToken(absToken, mockFS),
					WithIO(reader, writer),
				},
			},
			want: &svc{
				oauthConfig: wantOAuthCfg,
				credData:    []byte(credential),
				credMeta: sourceMeta{
					source: "file",
					path:   absCred,
				},
				token: wantToken,
				tokenMeta: sourceMeta{
					source: "file",
					path:   absToken,
				},
				scopes:      DefaultScopes,
				timeout:     defaultCallbackTimeout,
				browser:     true,
				interactive: true,
				ctx:         t.Context(),
				in:          reader,
				out:         writer,
			},
		},
		{
			name: "with no options",
			args: args{
				opts: []Option{WithContext(t.Context())},
			},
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
		t.Run(
			tt.name, func(t *testing.T) {
				got := NewY2BService(tt.args.opts...).(*svc)
				got.openURLFunc = nil
				got.state = ""
				want := tt.want.(*svc)
				want.openURLFunc = nil
				want.state = ""
				if !reflect.DeepEqual(got, want) {
					t.Errorf("NewY2BService() = %+v, want %+v", got, want)
				}
			},
		)
	}
}

func TestGetService_Errors(t *testing.T) {
	fsys := fstest.MapFS{}
	s := NewY2BService(WithCredential("not-a-valid-json-or-b64", fsys)).(*svc)

	_, err := s.GetService()
	if err == nil {
		t.Fatalf("GetService() error = nil, want non-nil")
	}
	if !strings.Contains(
		err.Error(), parseCredFailed,
	) && !strings.Contains(err.Error(), "failed to parse client secret") {
		t.Fatalf("GetService() error = %v, want contains %q", err, parseCredFailed)
	}
}
