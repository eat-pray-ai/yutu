// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package playlistItem

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewPlaylistItem(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IPlaylistItem[youtube.PlaylistItem]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"item1", "item2"}),
				WithTitle("Test Item"),
				WithDescription(new("Test item description")),
				WithKind("video"),
				WithKVideoId("video123"),
				WithKChannelId("channel123"),
				WithKPlaylistId("playlist123"),
				WithVideoId("video456"),
				WithPlaylistId("playlist456"),
				WithChannelId("channel456"),
				WithPrivacy("public"),
				WithMaxResults(50),
				WithOBOCO("owner123"),
				WithParts([]string{"snippet", "status"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &PlaylistItem{
				Service:     svc,
				Parts:       []string{"snippet", "status"},
				Output:      "json",
				Ids:         []string{"item1", "item2"},
				MaxResults:  50,
				ChannelId:   "channel456",
				OBOCO:       "owner123",
				Title:       "Test Item",
				Description: new("Test item description"),
				Kind:        "video",
				KVideoId:    "video123",
				KChannelId:  "channel123",
				KPlaylistId: "playlist123",
				VideoId:     "video456",
				PlaylistId:  "playlist456",
				Privacy:     "public",
			},
		},
		{
			name: "with no options",
			want: &PlaylistItem{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewPlaylistItem(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewPlaylistItem() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestPlaylistItem_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id and onBehalfOfContentOwner",
			opts: []Option{
				WithIds([]string{"item-id"}),
				WithOBOCO("owner-id"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("id") != "item-id" {
					t.Errorf("expected id=item-id, got %s", q.Get("id"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by playlistId",
			opts: []Option{WithPlaylistId("playlist-id"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("playlistId") != "playlist-id" {
					t.Errorf("expected playlistId=playlist-id, got %s", r.URL.Query().Get("playlistId"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by videoId",
			opts: []Option{WithVideoId("video-id"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("videoId") != "video-id" {
					t.Errorf("expected videoId=video-id, got %s", r.URL.Query().Get("videoId"))
				}
			},
			wantLen: 1,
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
							_, _ = io.WriteString(
								w, `{"items":[{"id":"item-1","snippet":{"title":"Item 1","resourceId":{"kind":"youtube#video","videoId":"video-1"}}}]}`,
							)
						},
					),
				)

				pi := NewPlaylistItem(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := pi.Get()
				if err != nil {
					t.Fatalf("PlaylistItem.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("PlaylistItem.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestPlaylistItem_List(t *testing.T) {
	common.RunListTest(t, `{
			"items": [
				{
					"id": "item-1",
					"snippet": {
						"title": "Item 1",
						"resourceId": {
							"kind": "youtube#video",
							"videoId": "video-1"
						}
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			pi := NewPlaylistItem(WithService(svc), WithOutput(output), WithIds([]string{"item-1"}))
			return pi.List
		},
	)
}

func TestPlaylistItem_List_ResourceKinds(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{
				"items": [
					{"id": "item-video", "snippet": {"title": "Video", "resourceId": {"kind": "youtube#video", "videoId": "video-id"}}},
					{"id": "item-channel", "snippet": {"title": "Channel", "resourceId": {"kind": "youtube#channel", "channelId": "channel-id"}}},
					{"id": "item-playlist", "snippet": {"title": "Playlist", "resourceId": {"kind": "youtube#playlist", "playlistId": "playlist-id"}}}
				]
			}`)
		}),
	)

	pi := NewPlaylistItem(WithService(svc), WithOutput("table"), WithMaxResults(3))
	var buf bytes.Buffer
	if err := pi.List(&buf); err != nil {
		t.Fatalf("PlaylistItem.List() error = %v", err)
	}
	output := buf.String()
	for _, want := range []string{"video-id", "channel-id", "playlist-id"} {
		if !strings.Contains(output, want) {
			t.Errorf("PlaylistItem.List() output = %q, want %q", output, want)
		}
	}
}

func TestPlaylistItem_List_PartialErrorAndPrintError(t *testing.T) {
	writeErr := errors.New("write failed")
	requestCount := 0
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				requestCount++
				w.Header().Set("Content-Type", "application/json")
				if requestCount == 1 {
					_, _ = io.WriteString(w, `{
						"items": [{"id": "item-1", "snippet": {"title": "Item 1"}}],
						"nextPageToken": "next-page"
					}`)
					return
				}
				http.Error(w, "server error", http.StatusInternalServerError)
			},
		),
	)

	pi := NewPlaylistItem(WithService(svc), WithOutput("table"), WithMaxResults(22))
	err := pi.List(common.ErrWriter{Err: writeErr})
	if err == nil || !strings.Contains(err.Error(), "get playlist item") {
		t.Errorf("PlaylistItem.List() error = %v, want error containing %q", err, "get playlist item")
	}
	if !errors.Is(err, writeErr) {
		t.Errorf("PlaylistItem.List() error = %v, want write error", err)
	}
}

func TestPlaylistItem_Insert(t *testing.T) {
	tests := []struct {
		name   string
		opts   []Option
		verify func(*http.Request)
	}{
		{
			name: "video with content owner and privacy",
			opts: []Option{
				WithPlaylistId("playlist-id"),
				WithKind("video"),
				WithKVideoId("video-id"),
				WithOBOCO("owner-id"),
				WithPrivacy("private"),
			},
			verify: func(r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
				}
			},
		},
		{
			name: "channel",
			opts: []Option{
				WithPlaylistId("playlist-id"),
				WithKind("channel"),
				WithKChannelId("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
			},
		},
		{
			name: "playlist",
			opts: []Option{
				WithPlaylistId("playlist-id"),
				WithKind("playlist"),
				WithKPlaylistId("playlist-id-2"),
			},
			verify: func(r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
			},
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
							_, _ = io.WriteString(w, `{"id":"new-item-id"}`)
						},
					),
				)

				pi := NewPlaylistItem(append([]Option{WithService(svc)}, tt.opts...)...)
				var buf bytes.Buffer
				if err := pi.Insert(&buf); err != nil {
					t.Fatalf("PlaylistItem.Insert() error = %v", err)
				}
			},
		)
	}
}

func TestPlaylistItem_Update(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"item-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public"}}]}`)
					return
				}
				if r.Method != http.MethodPut {
					t.Errorf("expected PUT, got %s", r.Method)
				}
				q := r.URL.Query()
				joined := strings.Join(q["part"], ",")
				if !strings.Contains(joined, "snippet") || !strings.Contains(joined, "status") {
					t.Errorf("expected part to contain snippet and status, got %v", q["part"])
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				var body youtube.PlaylistItem
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Snippet.Title != "Updated Title" || body.Snippet.Description != "Updated Description" || body.Status.PrivacyStatus != "private" {
					t.Errorf("unexpected update body: %+v %+v", body.Snippet, body.Status)
				}
				_, _ = io.WriteString(w, `{"id":"item-id","snippet":{"title":"Updated Title"}}`)
			},
		),
	)

	pi := NewPlaylistItem(
		WithService(svc),
		WithIds([]string{"item-id"}),
		WithTitle("Updated Title"),
		WithDescription(new("Updated Description")),
		WithPrivacy("private"),
		WithOBOCO("owner-id"),
		WithMaxResults(1),
	)
	var buf bytes.Buffer
	if err := pi.Update(&buf); err != nil {
		t.Fatalf("PlaylistItem.Update() error = %v", err)
	}
}

func TestPlaylistItem_Delete(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	pi := NewPlaylistItem(
		WithService(svc),
		WithIds([]string{"item-id"}),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := pi.Delete(&buf); err != nil {
		t.Fatalf("PlaylistItem.Delete() error = %v", err)
	}
}
