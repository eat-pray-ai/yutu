// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package thumbnail

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewThumbnail(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IThumbnail
	}{
		{
			name: "with all options",
			opts: []Option{
				WithVideoId("video123"),
				WithFile("/path/to/thumbnail.jpg"),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Thumbnail{
				Service: svc,
				Output:  "json",
				VideoId: "video123",
				File:    "/path/to/thumbnail.jpg",
			},
		},
		{
			name: "with no options",
			want: &Thumbnail{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewThumbnail(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewThumbnail() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestThumbnail_Set(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_thumbnail.jpg"), []byte("dummy image content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if r.URL.Query().Get("videoId") != "video-id" {
					t.Errorf(
						"expected videoId=video-id, got %s", r.URL.Query().Get("videoId"),
					)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{"items":[{"default":{"url":"https://example.com/thumb.jpg"}}]}`,
				)
			},
		),
	)

	thumb := NewThumbnail(
		WithService(svc),
		WithVideoId("video-id"),
		WithFile("test_thumbnail.jpg"),
		WithOutput("json"),
	)
	var buf bytes.Buffer
	if err := thumb.Set(&buf); err != nil {
		t.Fatalf("Thumbnail.Set() error = %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("https://example.com/thumb.jpg")) {
		t.Errorf("expected output to contain thumbnail URL, got %s", buf.String())
	}
}
