// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package playlistImage

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewPlaylistImage(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IPlaylistImage[youtube.PlaylistImage]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"image1", "image2"}),
				WithHeight(1080),
				WithPlaylistId("playlist123"),
				WithType("hero"),
				WithWidth(1920),
				WithFile("/path/to/image.jpg"),
				WithParent("parent123"),
				WithMaxResults(50),
				WithOBOCO("owner123"),
				WithOBOCOC("ownerChannel123"),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &PlaylistImage{
				Service:    svc,
				Parts:      []string{"id", "snippet"},
				Output:     "json",
				Ids:        []string{"image1", "image2"},
				MaxResults: 50,
				OBOCO:      "owner123",
				Height:     1080,
				PlaylistId: "playlist123",
				Type:       "hero",
				Width:      1920,
				File:       "/path/to/image.jpg",
				Parent:     "parent123",
				OBOCOC:     "ownerChannel123",
			},
		},
		{
			name: "with no options",
			want: &PlaylistImage{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewPlaylistImage(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewPlaylistImage() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestPlaylistImage_Get(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("parent") != "parent-id" {
					t.Errorf("expected parent=parent-id, got %s", q.Get("parent"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				if q.Get("onBehalfOfContentOwnerChannel") != "channel-id" {
					t.Errorf("expected onBehalfOfContentOwnerChannel=channel-id, got %s", q.Get("onBehalfOfContentOwnerChannel"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"items":[{"id":"image-1","snippet":{"type":"default"}}]}`)
			},
		),
	)

	pi := NewPlaylistImage(
		WithService(svc),
		WithParent("parent-id"),
		WithOBOCO("owner-id"),
		WithOBOCOC("channel-id"),
		WithMaxResults(1),
	)
	got, err := pi.Get()
	if err != nil {
		t.Fatalf("PlaylistImage.Get() error = %v", err)
	}
	if len(got) != 1 {
		t.Errorf("PlaylistImage.Get() got length = %d, want 1", len(got))
	}
}

func TestPlaylistImage_List(t *testing.T) {
	common.RunListTest(
		t, `{
			"items": [
				{
					"id": "image-1",
					"kind": "youtube#playlistImage",
					"snippet": {
						"playlistId": "playlist-1",
						"type": "default"
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			pi := NewPlaylistImage(WithService(svc), WithOutput(output), WithMaxResults(1))
			return pi.List
		},
	)
}

func TestPlaylistImage_Insert(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_image.jpg"), []byte("dummy image content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				if q.Get("onBehalfOfContentOwnerChannel") != "channel-id" {
					t.Errorf("expected onBehalfOfContentOwnerChannel=channel-id, got %s", q.Get("onBehalfOfContentOwnerChannel"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-image-id"}`)
			},
		),
	)

	pi := NewPlaylistImage(
		WithService(svc),
		WithPlaylistId("playlist-id"),
		WithType("default"),
		WithFile("test_image.jpg"),
		WithOBOCO("owner-id"),
		WithOBOCOC("channel-id"),
	)
	var buf bytes.Buffer
	if err := pi.Insert(&buf); err != nil {
		t.Fatalf("PlaylistImage.Insert() error = %v", err)
	}
}

func TestPlaylistImage_Update(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_image.jpg"), []byte("dummy image content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"image-id","snippet":{"type":"default"}}]}`)
					return
				}
				if r.Method != http.MethodPut {
					t.Errorf("expected PUT, got %s", r.Method)
				}
				q := r.URL.Query()
				joined := strings.Join(q["part"], ",")
				if !strings.Contains(joined, "id") || !strings.Contains(joined, "kind") || !strings.Contains(joined, "snippet") {
					t.Errorf("expected part to contain id, kind and snippet, got %v", q["part"])
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				_, _ = io.WriteString(w, `{"id":"image-id","snippet":{"type":"hero"}}`)
			},
		),
	)

	pi := NewPlaylistImage(
		WithService(svc),
		WithParent("parent-id"),
		WithMaxResults(1),
		WithType("hero"),
		WithOBOCO("owner-id"),
		WithFile("test_image.jpg"),
	)
	var buf bytes.Buffer
	if err := pi.Update(&buf); err != nil {
		t.Fatalf("PlaylistImage.Update() error = %v", err)
	}
}

func TestPlaylistImage_Delete(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("id") != "image-id" {
					t.Errorf("expected id=image-id, got %s", q.Get("id"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	pi := NewPlaylistImage(
		WithService(svc),
		WithIds([]string{"image-id"}),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := pi.Delete(&buf); err != nil {
		t.Fatalf("PlaylistImage.Delete() error = %v", err)
	}
}
