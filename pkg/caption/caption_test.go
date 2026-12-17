// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package caption

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestCaption_GetFields(t *testing.T) {
	c := NewCaption().(*Caption)
	if c.GetFields() == nil {
		t.Error("Caption.GetFields() is nil")
	}
}

func TestNewCaption(t *testing.T) {
	type args struct {
		opts []Option
	}

	svc := &youtube.Service{}

	tests := []struct {
		name string
		args args
		want ICaption[youtube.Caption]
	}{
		{
			name: "with all options",
			args: args{
				opts: []Option{
					WithIds([]string{"caption1", "caption2"}),
					WithFile("/path/to/file.srt"),
					WithAudioTrackType("primary"),
					WithIsAutoSynced(new(true)),
					WithIsCC(new(true)),
					WithIsDraft(new(true)),
					WithIsEasyReader(new(true)),
					WithIsLarge(new(true)),
					WithLanguage("en"),
					WithName("English Captions"),
					WithTrackKind("standard"),
					WithOBO("channel123"),
					WithOBOCO("owner123"),
					WithVideoId("video123"),
					WithTfmt("srt"),
					WithTlang("es"),
					WithService(svc),
				},
			},
			want: &Caption{
				Service:        svc,
				Ids:            []string{"caption1", "caption2"},
				OBOCO:          "owner123",
				File:           "/path/to/file.srt",
				AudioTrackType: "primary",
				IsAutoSynced:   new(true),
				IsCC:           new(true),
				IsDraft:        new(true),
				IsEasyReader:   new(true),
				IsLarge:        new(true),
				Language:       "en",
				Name:           "English Captions",
				TrackKind:      "standard",
				OBO:            "channel123",
				VideoId:        "video123",
				Tfmt:           "srt",
				Tlang:          "es",
			},
		},
		{
			name: "with no options",
			args: args{
				opts: []Option{},
			},
			want: &Caption{Fields: common.Fields{}},
		},
		{
			name: "with nil boolean options",
			args: args{
				opts: []Option{
					WithIsAutoSynced(nil),
					WithIsCC(nil),
					WithIsDraft(nil),
					WithIsEasyReader(nil),
					WithIsLarge(nil),
				},
			},
			want: &Caption{Fields: common.Fields{}},
		},
		{
			name: "with false boolean options",
			args: args{
				opts: []Option{
					WithIsAutoSynced(new(false)),
					WithIsCC(new(false)),
					WithIsDraft(new(false)),
					WithIsEasyReader(new(false)),
					WithIsLarge(new(false)),
				},
			},
			want: &Caption{
				Fields:       common.Fields{},
				IsAutoSynced: new(false),
				IsCC:         new(false),
				IsDraft:      new(false),
				IsEasyReader: new(false),
				IsLarge:      new(false),
			},
		},
		{
			name: "with empty string values",
			args: args{
				opts: []Option{
					WithFile(""),
					WithAudioTrackType(""),
					WithLanguage(""),
					WithName(""),
					WithTrackKind(""),
					WithOBO(""),
					WithOBOCO(""),
					WithVideoId(""),
					WithTfmt(""),
					WithTlang(""),
				},
			},
			want: &Caption{
				OBOCO:          "",
				File:           "",
				AudioTrackType: "",
				Language:       "",
				Name:           "",
				TrackKind:      "",
				OBO:            "",
				VideoId:        "",
				Tfmt:           "",
				Tlang:          "",
			},
		},
		{
			name: "with partial options",
			args: args{
				opts: []Option{
					WithIds([]string{"caption1"}),
					WithLanguage("fr"),
					WithVideoId("video456"),
					WithIsCC(new(true)),
				},
			},
			want: &Caption{
				Ids:      []string{"caption1"},
				Language: "fr",
				VideoId:  "video456",
				IsCC:     new(true),
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewCaption(tt.args.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewCaption() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestCaption_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
		wantErr bool
	}{
		{
			name: "get captions with videoId",
			opts: []Option{
				WithVideoId("video-id"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("videoId") != "video-id" {
					t.Errorf(
						"expected videoId=video-id, got %s", r.URL.Query().Get("videoId"),
					)
				}
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "get captions with ids",
			opts: []Option{
				WithVideoId("video-id"),
				WithIds([]string{"id1", "id2"}),
			},
			verify: func(r *http.Request) {
				ids := r.URL.Query()["id"]
				if len(ids) != 2 || ids[0] != "id1" || ids[1] != "id2" {
					t.Errorf("expected id=[id1 id2], got %v", ids)
				}
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "get captions with onBehalfOf",
			opts: []Option{
				WithVideoId("video-id"),
				WithOBO("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOf") != "channel-id" {
					t.Errorf(
						"expected onBehalfOf=channel-id, got %s",
						r.URL.Query().Get("onBehalfOf"),
					)
				}
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "get captions with onBehalfOfContentOwner",
			opts: []Option{
				WithVideoId("video-id"),
				WithOBOCO("content-owner"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf(
						"expected onBehalfOfContentOwner=content-owner, got %s",
						r.URL.Query().Get("onBehalfOfContentOwner"),
					)
				}
			},
			wantLen: 2,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							w.Header().Set("Content-Type", "application/json")
							_, _ = w.Write(
								[]byte(`{
					"items": [
						{"id": "1", "snippet": {"videoId": "video-id"}},
						{"id": "2", "snippet": {"videoId": "video-id"}}
					]
				}`),
							)
						},
					),
				)

				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				got, err := c.Get()
				if (err != nil) != tt.wantErr {
					t.Errorf("Caption.Get() error = %v, wantErr %v", err, tt.wantErr)
					return
				}
				if len(got) != tt.wantLen {
					t.Errorf(
						"Caption.Get() got length = %v, want %v", len(got), tt.wantLen,
					)
				}
			},
		)
	}
}

func TestCaption_List(t *testing.T) {
	common.RunListTest(
		t,
		`{"items": [{"id": "caption-1", "snippet": {"videoId": "video-1", "name": "English", "language": "en"}}]}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			c := NewCaption(
				WithService(svc),
				WithOutput(output),
				WithVideoId("video-1"),
			)
			return c.List
		},
	)
}

func TestCaption_Insert(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantErr bool
	}{
		{
			name: "insert caption",
			opts: []Option{
				WithVideoId("video-id"),
				WithLanguage("en"),
				WithName("English"),
				WithFile("test_caption.srt"),
			},
			verify: func(r *http.Request) {
				if r.Method != "POST" {
					t.Errorf("expected POST, got %s", r.Method)
				}
			},
			wantErr: false,
		},
		{
			name: "insert caption with onBehalfOf",
			opts: []Option{
				WithVideoId("video-id"),
				WithFile("test_caption.srt"),
				WithOBO("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOf") != "channel-id" {
					t.Errorf(
						"expected onBehalfOf=channel-id, got %s",
						r.URL.Query().Get("onBehalfOf"),
					)
				}
			},
			wantErr: false,
		},
		{
			name: "insert caption with onBehalfOfContentOwner",
			opts: []Option{
				WithVideoId("video-id"),
				WithFile("test_caption.srt"),
				WithOBOCO("content-owner"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf(
						"expected onBehalfOfContentOwner=content-owner, got %s",
						r.URL.Query().Get("onBehalfOfContentOwner"),
					)
				}
			},
			wantErr: false,
		},
	}

	err := os.WriteFile(
		"test_caption.srt", []byte("1\n00:00:01,000 --> 00:00:04,000\nHello"), 0644,
	)
	if err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}
	defer func() { _ = os.Remove("test_caption.srt") }()

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							w.Header().Set("Content-Type", "application/json")
							_, _ = w.Write([]byte(`{"id": "new-caption-id", "snippet": {"videoId": "video-id"}}`))
						},
					),
				)

				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				var buf bytes.Buffer
				if err := c.Insert(&buf); (err != nil) != tt.wantErr {
					t.Errorf("Caption.Insert() error = %v, wantErr %v", err, tt.wantErr)
				}
			},
		)
	}
}

func TestCaption_Update(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantErr bool
	}{
		{
			name: "update caption",
			opts: []Option{
				WithVideoId("video-id"),
				WithIds([]string{"caption-id"}),
				WithLanguage("es"),
			},
			verify: func(r *http.Request) {
				switch r.Method {
				case "PUT":
					if r.URL.Query().Get("part") != "snippet" {
						t.Errorf("expected part=snippet, got %s", r.URL.Query().Get("part"))
					}
				case "GET":
					if r.URL.Query().Get("videoId") != "video-id" {
						t.Errorf(
							"expected videoId=video-id, got %s", r.URL.Query().Get("videoId"),
						)
					}
				default:
					t.Errorf("unexpected method %s", r.Method)
				}
			},
			wantErr: false,
		},
		{
			name: "update caption with onBehalfOf",
			opts: []Option{
				WithVideoId("video-id"),
				WithIds([]string{"caption-id"}),
				WithOBO("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.Method == "PUT" {
					if r.URL.Query().Get("onBehalfOf") != "channel-id" {
						t.Errorf(
							"expected onBehalfOf=channel-id, got %s",
							r.URL.Query().Get("onBehalfOf"),
						)
					}
				}
			},
			wantErr: false,
		},
		{
			name: "update caption with onBehalfOfContentOwner",
			opts: []Option{
				WithVideoId("video-id"),
				WithIds([]string{"caption-id"}),
				WithOBOCO("content-owner"),
			},
			verify: func(r *http.Request) {
				if r.Method == "PUT" {
					if r.URL.Query().Get("onBehalfOfContentOwner") != "content-owner" {
						t.Errorf(
							"expected onBehalfOfContentOwner=content-owner, got %s",
							r.URL.Query().Get("onBehalfOfContentOwner"),
						)
					}
				}
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							w.Header().Set("Content-Type", "application/json")
							if r.Method == "GET" {
								_, _ = w.Write(
									[]byte(`{
						"items": [
							{"id": "caption-id", "snippet": {"videoId": "video-id", "language": "en"}}
						]
					}`),
								)
							} else {
								_, _ = w.Write([]byte(`{"id": "caption-id", "snippet": {"videoId": "video-id", "language": "es"}}`))
							}
						},
					),
				)

				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				var buf bytes.Buffer
				if err := c.Update(&buf); (err != nil) != tt.wantErr {
					t.Errorf("Caption.Update() error = %v, wantErr %v", err, tt.wantErr)
				}
			},
		)
	}
}

func TestCaption_Delete(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantErr bool
	}{
		{
			name: "delete caption",
			opts: []Option{
				WithIds([]string{"caption-id"}),
			},
			verify: func(r *http.Request) {
				if r.Method != "DELETE" {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
			},
			wantErr: false,
		},
		{
			name: "delete caption with onBehalfOf",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithOBO("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOf") != "channel-id" {
					t.Errorf(
						"expected onBehalfOf=channel-id, got %s",
						r.URL.Query().Get("onBehalfOf"),
					)
				}
			},
			wantErr: false,
		},
		{
			name: "delete caption with onBehalfOfContentOwner",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithOBOCO("content-owner"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf(
						"expected onBehalfOfContentOwner=content-owner, got %s",
						r.URL.Query().Get("onBehalfOfContentOwner"),
					)
				}
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							w.WriteHeader(http.StatusNoContent)
						},
					),
				)

				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				var buf bytes.Buffer
				if err := c.Delete(&buf); (err != nil) != tt.wantErr {
					t.Errorf("Caption.Delete() error = %v, wantErr %v", err, tt.wantErr)
				}
			},
		)
	}
}

func TestCaption_Download(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantErr bool
	}{
		{
			name: "download caption",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
			},
			verify: func(r *http.Request) {
				if r.Method != "GET" {
					t.Errorf("expected GET, got %s", r.Method)
				}
			},
			wantErr: false,
		},
		{
			name: "download caption with tfmt",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
				WithTfmt("vtt"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("tfmt") != "vtt" {
					t.Errorf("expected tfmt=vtt, got %s", r.URL.Query().Get("tfmt"))
				}
			},
			wantErr: false,
		},
		{
			name: "download caption with tlang",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
				WithTlang("es"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("tlang") != "es" {
					t.Errorf("expected tlang=es, got %s", r.URL.Query().Get("tlang"))
				}
			},
			wantErr: false,
		},
		{
			name: "download caption with onBehalfOf",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
				WithOBO("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOf") != "channel-id" {
					t.Errorf(
						"expected onBehalfOf=channel-id, got %s",
						r.URL.Query().Get("onBehalfOf"),
					)
				}
			},
			wantErr: false,
		},
		{
			name: "download caption with onBehalfOfContentOwner",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
				WithOBOCO("content-owner"),
			},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf(
						"expected onBehalfOfContentOwner=content-owner, got %s",
						r.URL.Query().Get("onBehalfOfContentOwner"),
					)
				}
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:04,000\nDownloaded Caption"))
						},
					),
				)

				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				var buf bytes.Buffer
				if err := c.Download(&buf); (err != nil) != tt.wantErr {
					t.Errorf("Caption.Download() error = %v, wantErr %v", err, tt.wantErr)
				}
				defer func() { _ = os.Remove("downloaded.srt") }()
			},
		)
	}
}

func TestCaption_Insert_Error(t *testing.T) {
	tmpDir := t.TempDir()
	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := pkg.Root
	pkg.Root = root
	t.Cleanup(func() {
		pkg.Root = oldRoot
		_ = root.Close()
	})

	if err := os.WriteFile(
		filepath.Join(tmpDir, "test.srt"), []byte("content"), 0644,
	); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		file      string
		handler   http.HandlerFunc
		targetErr error
	}{
		{
			name: "file open error",
			file: "non_existent.srt",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
		},
		{
			name: "blocked credential file",
			file: "client_secret.json",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			targetErr: pkg.ErrBlockedFile,
		},
		{
			name: "api error",
			file: "test.srt",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(t, tt.handler)
				c := NewCaption(WithFile(tt.file), WithService(svc))
				err := c.Insert(&bytes.Buffer{})
				if err == nil {
					t.Fatalf("Caption.Insert() error = nil, want error")
				}
				if tt.targetErr != nil && !errors.Is(err, tt.targetErr) {
					t.Errorf("Caption.Insert() error = %v, want %v", err, tt.targetErr)
				}
			},
		)
	}
}

func TestCaption_Update_Error(t *testing.T) {
	tmpDir := t.TempDir()
	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := pkg.Root
	pkg.Root = root
	t.Cleanup(func() {
		pkg.Root = oldRoot
		_ = root.Close()
	})

	tests := []struct {
		name      string
		opts      []Option
		handler   http.HandlerFunc
		targetErr error
	}{
		{
			name: "file open error",
			opts: []Option{WithFile("non_existent.srt"), WithVideoId("v1")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"items": [{"id": "1", "snippet": {"videoId": "v1"}}]}`))
			},
		},
		{
			name: "get error",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
		{
			name: "no caption found",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"items": []}`))
			},
			targetErr: common.ErrNotFound,
		},
		{
			name: "api update error",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"items": [{"id": "1", "snippet": {"videoId": "v1"}}]}`))
					return
				}
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(t, tt.handler)
				opts := append([]Option{WithService(svc)}, tt.opts...)
				c := NewCaption(opts...)
				err := c.Update(&bytes.Buffer{})
				if err == nil {
					t.Fatalf("Caption.Update() error = nil, want error")
				}
				if tt.targetErr != nil && !errors.Is(err, tt.targetErr) {
					t.Errorf("Caption.Update() error = %v, want %v", err, tt.targetErr)
				}
			},
		)
	}
}

func TestCaption_Delete_Error(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		),
	)

	c := NewCaption(WithService(svc), WithIds([]string{"id1"}))
	if err := c.Delete(&bytes.Buffer{}); err == nil {
		t.Error("expected error from Delete, got nil")
	}
}

func TestCaption_Download_Error(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		handler http.HandlerFunc
	}{
		{
			name: "api error",
			file: "out.srt",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
		{
			name: "file creation error",
			file: t.TempDir(),
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("content"))
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(t, tt.handler)
				c := NewCaption(
					WithService(svc), WithIds([]string{"id1"}), WithFile(tt.file),
				)
				if err := c.Download(&bytes.Buffer{}); err == nil {
					t.Errorf("Caption.Download() error = nil, want error")
				}
			},
		)
	}
}
