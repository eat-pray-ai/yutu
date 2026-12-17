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
	"slices"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewCaption(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ICaption[youtube.Caption]
	}{
		{
			name: "with all options",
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
			want: &Caption{},
		},
		{
			name: "nil boolean options do not overwrite",
			opts: []Option{
				WithIsAutoSynced(new(false)),
				WithIsCC(new(false)),
				WithIsDraft(new(false)),
				WithIsEasyReader(new(false)),
				WithIsLarge(new(false)),
				WithIsAutoSynced(nil),
				WithIsCC(nil),
				WithIsDraft(nil),
				WithIsEasyReader(nil),
				WithIsLarge(nil),
			},
			want: &Caption{
				IsAutoSynced: new(false),
				IsCC:         new(false),
				IsDraft:      new(false),
				IsEasyReader: new(false),
				IsLarge:      new(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewCaption(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewCaption() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestCaption_Get(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("videoId") != "video-id" {
					t.Errorf("expected videoId=video-id, got %s", q.Get("videoId"))
				}
				if !slices.Equal(q["id"], []string{"id1", "id2"}) {
					t.Errorf("expected id=[id1 id2], got %v", q["id"])
				}
				if q.Get("onBehalfOf") != "channel-id" {
					t.Errorf("expected onBehalfOf=channel-id, got %s", q.Get("onBehalfOf"))
				}
				if q.Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf("expected onBehalfOfContentOwner=content-owner, got %s", q.Get("onBehalfOfContentOwner"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{"items":[{"id":"1","snippet":{"videoId":"video-id"}},{"id":"2","snippet":{"videoId":"video-id"}}]}`,
				)
			},
		),
	)

	c := NewCaption(
		WithService(svc),
		WithVideoId("video-id"),
		WithIds([]string{"id1", "id2"}),
		WithOBO("channel-id"),
		WithOBOCO("content-owner"),
	)
	got, err := c.Get()
	if err != nil {
		t.Fatalf("Caption.Get() error = %v", err)
	}
	if len(got) != 2 {
		t.Errorf("Caption.Get() got length = %d, want 2", len(got))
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
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_caption.srt"),
		[]byte("1\n00:00:01,000 --> 00:00:04,000\nHello"),
		0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	tests := []struct {
		name      string
		opts      []Option
		handler   http.HandlerFunc
		wantErr   bool
		targetErr error
	}{
		{
			name: "insert caption with options",
			opts: []Option{
				WithVideoId("video-id"),
				WithLanguage("en"),
				WithName("English"),
				WithFile("test_caption.srt"),
				WithOBO("channel-id"),
				WithOBOCO("content-owner"),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("onBehalfOf") != "channel-id" {
					t.Errorf("expected onBehalfOf=channel-id, got %s", q.Get("onBehalfOf"))
				}
				if q.Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf("expected onBehalfOfContentOwner=content-owner, got %s", q.Get("onBehalfOfContentOwner"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-caption-id","snippet":{"videoId":"video-id"}}`)
			},
		},
		{
			name: "file open error",
			opts: []Option{WithFile("non_existent.srt")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			wantErr: true,
		},
		{
			name: "blocked credential file",
			opts: []Option{WithFile("client_secret.json")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			wantErr:   true,
			targetErr: pkg.ErrBlockedFile,
		},
		{
			name: "api error",
			opts: []Option{WithFile("test_caption.srt")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestService(t, tt.handler)
			c := NewCaption(append([]Option{WithService(svc)}, tt.opts...)...)
			err := c.Insert(&bytes.Buffer{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Caption.Insert() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.targetErr != nil && !errors.Is(err, tt.targetErr) {
				t.Errorf("Caption.Insert() error = %v, want %v", err, tt.targetErr)
			}
		})
	}
}

func TestCaption_Update(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(filepath.Join(tmpDir, "test_caption.srt"), []byte("1\n00:00:00,000 --> 00:00:01,000\nHi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		opts      []Option
		handler   http.HandlerFunc
		wantErr   bool
		targetErr error
	}{
		{
			name: "update caption with options",
			opts: []Option{
				WithVideoId("video-id"),
				WithIds([]string{"caption-id"}),
				WithAudioTrackType("primary"),
				WithIsAutoSynced(new(true)),
				WithIsCC(new(true)),
				WithIsDraft(new(true)),
				WithIsEasyReader(new(false)),
				WithIsLarge(new(false)),
				WithLanguage("es"),
				WithName("Spanish"),
				WithTrackKind("standard"),
				WithFile("test_caption.srt"),
				WithOBO("channel-id"),
				WithOBOCO("content-owner"),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					if got := r.URL.Query().Get("videoId"); got != "video-id" {
						t.Errorf("expected videoId=video-id, got %s", got)
					}
					_, _ = io.WriteString(w, `{"items":[{"id":"caption-id","snippet":{"videoId":"video-id","language":"en"}}]}`)
					return
				}
				if r.Method != http.MethodPut {
					t.Errorf("unexpected method %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("part") != "snippet" {
					t.Errorf("expected part=snippet, got %s", q.Get("part"))
				}
				if q.Get("onBehalfOf") != "channel-id" {
					t.Errorf("expected onBehalfOf=channel-id, got %s", q.Get("onBehalfOf"))
				}
				if q.Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf("expected onBehalfOfContentOwner=content-owner, got %s", q.Get("onBehalfOfContentOwner"))
				}
				_, _ = io.WriteString(w, `{"id":"caption-id","snippet":{"videoId":"video-id","language":"es"}}`)
			},
		},
		{
			name: "file open error",
			opts: []Option{WithFile("non_existent.srt"), WithVideoId("v1")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[{"id":"1","snippet":{"videoId":"v1"}}]}`)
			},
			wantErr: true,
		},
		{
			name: "get error",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
		{
			name: "no caption found",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[]}`)
			},
			wantErr:   true,
			targetErr: common.ErrNotFound,
		},
		{
			name: "api update error",
			opts: []Option{WithVideoId("v1")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"items":[{"id":"1","snippet":{"videoId":"v1"}}]}`)
					return
				}
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestService(t, tt.handler)
			c := NewCaption(append([]Option{WithService(svc)}, tt.opts...)...)
			err := c.Update(&bytes.Buffer{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Caption.Update() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.targetErr != nil && !errors.Is(err, tt.targetErr) {
				t.Errorf("Caption.Update() error = %v, want %v", err, tt.targetErr)
			}
		})
	}
}

func TestCaption_Delete(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		handler http.HandlerFunc
		wantErr bool
	}{
		{
			name: "delete caption with options",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithOBO("channel-id"),
				WithOBOCO("content-owner"),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("onBehalfOf") != "channel-id" {
					t.Errorf("expected onBehalfOf=channel-id, got %s", q.Get("onBehalfOf"))
				}
				if q.Get("onBehalfOfContentOwner") != "content-owner" {
					t.Errorf("expected onBehalfOfContentOwner=content-owner, got %s", q.Get("onBehalfOfContentOwner"))
				}
				w.WriteHeader(http.StatusNoContent)
			},
		},
		{
			name: "api error",
			opts: []Option{WithIds([]string{"id1"})},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestService(t, tt.handler)
			c := NewCaption(append([]Option{WithService(svc)}, tt.opts...)...)
			if err := c.Delete(&bytes.Buffer{}); (err != nil) != tt.wantErr {
				t.Errorf("Caption.Delete() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCaption_Download(t *testing.T) {
	common.UseTempRoot(t)

	tests := []struct {
		name    string
		opts    []Option
		handler http.HandlerFunc
		wantErr bool
	}{
		{
			name: "download caption with options",
			opts: []Option{
				WithIds([]string{"caption-id"}),
				WithFile("downloaded.srt"),
				WithTfmt("vtt"),
				WithTlang("es"),
				WithOBO("channel-id"),
				WithOBOCO("content-owner"),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}
				q := r.URL.Query()
				for k, want := range map[string]string{
					"tfmt":                   "vtt",
					"tlang":                  "es",
					"onBehalfOf":             "channel-id",
					"onBehalfOfContentOwner": "content-owner",
				} {
					if got := q.Get(k); got != want {
						t.Errorf("expected %s=%s, got %s", k, want, got)
					}
				}
				_, _ = io.WriteString(w, "1\n00:00:01,000 --> 00:00:04,000\nDownloaded Caption")
			},
		},
		{
			name: "api error",
			opts: []Option{WithIds([]string{"id1"}), WithFile("out.srt")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
		{
			name: "file creation error",
			opts: []Option{WithIds([]string{"id1"}), WithFile(".")},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "content")
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestService(t, tt.handler)
			c := NewCaption(append([]Option{WithService(svc)}, tt.opts...)...)
			if err := c.Download(&bytes.Buffer{}); (err != nil) != tt.wantErr {
				t.Errorf("Caption.Download() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
