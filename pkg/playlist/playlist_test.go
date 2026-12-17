// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package playlist

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewPlaylist(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IPlaylist[youtube.Playlist]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"playlist1", "playlist2"}),
				WithTitle("Test Playlist"),
				WithDescription(new("Test playlist description")),
				WithTags([]string{"tag1", "tag2", "tag3"}),
				WithLanguage(new("en")),
				WithChannelId("channel123"),
				WithPrivacy("public"),
				WithHl("en"),
				WithMaxResults(50),
				WithMine(new(true)),
				WithOBOCO("owner123"),
				WithOBOCOC("ownerChannel123"),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Playlist{
				Service:     svc,
				Parts:       []string{"id", "snippet"},
				Output:      "json",
				Ids:         []string{"playlist1", "playlist2"},
				MaxResults:  50,
				Hl:          "en",
				ChannelId:   "channel123",
				OBOCO:       "owner123",
				Title:       "Test Playlist",
				Description: new("Test playlist description"),
				Tags:        []string{"tag1", "tag2", "tag3"},
				Language:    new("en"),
				Privacy:     "public",
				Mine:        new(true),
				OBOCOC:      "ownerChannel123",
			},
		},
		{
			name: "with no options",
			want: &Playlist{},
		},
		{
			name: "nil boolean option does not overwrite",
			opts: []Option{
				WithMine(new(false)),
				WithMine(nil),
			},
			want: &Playlist{Mine: new(false)},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewPlaylist(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewPlaylist() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestPlaylist_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id with hl and content owner options",
			opts: []Option{
				WithIds([]string{"playlist-id"}),
				WithHl("es"),
				WithOBOCO("owner-id"),
				WithOBOCOC("owner-channel-id"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("id") != "playlist-id" {
					t.Errorf("expected id=playlist-id, got %s", q.Get("id"))
				}
				if q.Get("hl") != "es" {
					t.Errorf("expected hl=es, got %s", q.Get("hl"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				if q.Get("onBehalfOfContentOwnerChannel") != "owner-channel-id" {
					t.Errorf("expected onBehalfOfContentOwnerChannel=owner-channel-id, got %s", q.Get("onBehalfOfContentOwnerChannel"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by channelId",
			opts: []Option{WithChannelId("channel-id"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("channelId") != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", r.URL.Query().Get("channelId"))
				}
			},
			wantLen: 1,
		},
		{
			name: "mine",
			opts: []Option{WithMine(new(true)), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("mine") != "true" {
					t.Errorf("expected mine=true, got %s", r.URL.Query().Get("mine"))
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
								w, `{"items":[{"id":"playlist-1","snippet":{"title":"Playlist 1"}}]}`,
							)
						},
					),
				)

				p := NewPlaylist(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := p.Get()
				if err != nil {
					t.Fatalf("Playlist.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Playlist.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestPlaylist_List(t *testing.T) {
	common.RunListTest(
		t, `{
			"items": [
				{
					"id": "playlist-1",
					"snippet": {
						"channelId": "channel-1",
						"title": "Playlist 1"
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			p := NewPlaylist(
				WithService(svc), WithOutput(output), WithIds([]string{"playlist-1"}), WithMaxResults(1),
			)
			return p.List
		},
	)
}

func TestPlaylist_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-playlist-id"}`)
			},
		),
	)

	p := NewPlaylist(
		WithService(svc),
		WithTitle("New Playlist"),
		WithDescription(new("Description")),
		WithPrivacy("public"),
	)
	var buf bytes.Buffer
	if err := p.Insert(&buf); err != nil {
		t.Fatalf("Playlist.Insert() error = %v", err)
	}
}

func TestPlaylist_Update(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"playlist-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public"}}]}`)
					return
				}
				parts := r.URL.Query()["part"]
				joined := strings.Join(parts, ",")
				if !strings.Contains(joined, "snippet") || !strings.Contains(joined, "status") {
					t.Errorf("expected part to contain snippet and status, got %v", parts)
				}
				if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
				}
				var pl youtube.Playlist
				if err := json.UnmarshalRead(r.Body, &pl); err != nil {
					t.Fatalf("failed to decode body: %v", err)
				}
				if pl.Snippet.Title != "Updated Title" || pl.Snippet.Description != "Updated Description" || pl.Snippet.DefaultLanguage != "en" || pl.Status.PrivacyStatus != "private" {
					t.Errorf("unexpected updated playlist: %+v %+v", pl.Snippet, pl.Status)
				}
				_, _ = io.WriteString(w, `{"id":"playlist-id","snippet":{"title":"Updated Title"}}`)
			},
		),
	)

	p := NewPlaylist(
		WithService(svc),
		WithIds([]string{"playlist-id"}),
		WithTitle("Updated Title"),
		WithDescription(new("Updated Description")),
		WithTags([]string{"tag1", "tag2"}),
		WithLanguage(new("en")),
		WithPrivacy("private"),
		WithOBOCO("owner-id"),
		WithMaxResults(1),
	)
	var buf bytes.Buffer
	if err := p.Update(&buf); err != nil {
		t.Fatalf("Playlist.Update() error = %v", err)
	}
}

func TestPlaylist_Delete(t *testing.T) {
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

	p := NewPlaylist(
		WithService(svc),
		WithIds([]string{"playlist-id"}),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := p.Delete(&buf); err != nil {
		t.Fatalf("Playlist.Delete() error = %v", err)
	}
}
