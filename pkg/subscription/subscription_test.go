// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package subscription

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewSubscription(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ISubscription[youtube.Subscription]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"sub1", "sub2"}),
				WithSubscriberChannelId("subscriber123"),
				WithDescription("Test subscription description"),
				WithChannelId("channel123"),
				WithForChannelId("forChannel123"),
				WithMaxResults(50),
				WithFor("mine"),
				WithOBOCO("owner123"),
				WithOBOCOC("ownerChannel123"),
				WithOrder("relevance"),
				WithTitle("Test Subscription"),
				WithParts([]string{"snippet", "contentDetails"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Subscription{
				Service:             svc,
				Parts:               []string{"snippet", "contentDetails"},
				Output:              "json",
				Ids:                 []string{"sub1", "sub2"},
				MaxResults:          50,
				ChannelId:           "channel123",
				OBOCO:               "owner123",
				SubscriberChannelId: "subscriber123",
				Description:         "Test subscription description",
				ForChannelId:        "forChannel123",
				For:                 "mine",
				OBOCOC:              "ownerChannel123",
				Order:               "relevance",
				Title:               "Test Subscription",
			},
		},
		{
			name: "with no options",
			want: &Subscription{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewSubscription(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewSubscription() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestSubscription_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id and onBehalfOfContentOwner",
			opts: []Option{
				WithIds([]string{"sub-id"}),
				WithOBOCO("owner-id"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("id") != "sub-id" {
					t.Errorf("expected id=sub-id, got %s", q.Get("id"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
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
			opts: []Option{WithFor("mine"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("mine") != "true" {
					t.Errorf("expected mine=true, got %s", r.URL.Query().Get("mine"))
				}
			},
			wantLen: 1,
		},
		{
			name: "myRecentSubscribers",
			opts: []Option{WithFor("myRecentSubscribers"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("myRecentSubscribers") != "true" {
					t.Errorf("expected myRecentSubscribers=true, got %s", r.URL.Query().Get("myRecentSubscribers"))
				}
			},
			wantLen: 1,
		},
		{
			name: "mySubscribers",
			opts: []Option{WithFor("mySubscribers"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("mySubscribers") != "true" {
					t.Errorf("expected mySubscribers=true, got %s", r.URL.Query().Get("mySubscribers"))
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
								w, `{"items":[{"id":"sub-1","snippet":{"title":"Subscription 1"}}]}`,
							)
						},
					),
				)

				s := NewSubscription(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := s.Get()
				if err != nil {
					t.Fatalf("Subscription.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Subscription.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestSubscription_List(t *testing.T) {
	common.RunListTest(
		t, `{
			"items": [
				{
					"id": "sub-1",
					"snippet": {
						"resourceId": {
							"kind": "youtube#channel",
							"channelId": "channel-1"
						},
						"title": "Channel 1"
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			s := NewSubscription(
				WithService(svc), WithOutput(output), WithIds([]string{"sub-1"}),
			)
			return s.List
		},
	)
}

func TestSubscription_List_ResourceKinds(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{
				"items": [
					{"id": "sub-video", "snippet": {"title": "Video", "resourceId": {"kind": "youtube#video", "videoId": "video-id"}}},
					{"id": "sub-channel", "snippet": {"title": "Channel", "resourceId": {"kind": "youtube#channel", "channelId": "channel-id"}}},
					{"id": "sub-playlist", "snippet": {"title": "Playlist", "resourceId": {"kind": "youtube#playlist", "playlistId": "playlist-id"}}}
				]
			}`)
		}),
	)

	s := NewSubscription(WithService(svc), WithOutput("table"), WithMaxResults(3))
	var buf bytes.Buffer
	if err := s.List(&buf); err != nil {
		t.Fatalf("Subscription.List() error = %v", err)
	}
	output := buf.String()
	for _, want := range []string{"video-id", "channel-id", "playlist-id"} {
		if !strings.Contains(output, want) {
			t.Errorf("Subscription.List() output = %q, want %q", output, want)
		}
	}
}

func TestSubscription_List_PartialErrorAndPrintError(t *testing.T) {
	writeErr := errors.New("write failed")
	requestCount := 0
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				requestCount++
				w.Header().Set("Content-Type", "application/json")
				if requestCount == 1 {
					_, _ = io.WriteString(w, `{
						"items": [{"id": "sub-1", "snippet": {"title": "Channel 1", "resourceId": {"kind": "youtube#channel", "channelId": "channel-1"}}}],
						"nextPageToken": "next-page"
					}`)
					return
				}
				http.Error(w, "server error", http.StatusInternalServerError)
			},
		),
	)

	s := NewSubscription(WithService(svc), WithOutput("table"), WithMaxResults(22))
	err := s.List(common.ErrWriter{Err: writeErr})
	if err == nil || !strings.Contains(err.Error(), "get subscription") {
		t.Errorf("Subscription.List() error = %v, want error containing %q", err, "get subscription")
	}
	if !errors.Is(err, writeErr) {
		t.Errorf("Subscription.List() error = %v, want write error", err)
	}
}

func TestSubscription_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				var body struct {
					Snippet struct {
						ResourceId struct {
							ChannelId string `json:"channelId"`
						} `json:"resourceId"`
						Title       string `json:"title"`
						Description string `json:"description"`
						ChannelId   string `json:"channelId"`
					} `json:"snippet"`
				}
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				if body.Snippet.ResourceId.ChannelId != "channel-id" || body.Snippet.Title != "my-title" || body.Snippet.Description != "my-description" || body.Snippet.ChannelId != "subscriber-channel-id" {
					t.Errorf("unexpected subscription snippet: %+v", body.Snippet)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-sub-id"}`)
			},
		),
	)

	s := NewSubscription(
		WithService(svc),
		WithChannelId("channel-id"),
		WithTitle("my-title"),
		WithDescription("my-description"),
		WithSubscriberChannelId("subscriber-channel-id"),
	)
	var buf bytes.Buffer
	if err := s.Insert(&buf); err != nil {
		t.Fatalf("Subscription.Insert() error = %v", err)
	}
}

func TestSubscription_Delete(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single subscription",
			ids:        []string{"sub-id"},
			wantOutSub: "Subscription sub-id deleted",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"sub-1", "sub-2"},
			failID:     "sub-1",
			wantErrSub: "delete subscription",
			wantOutSub: "Subscription sub-2 deleted",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotIDs []string
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				id := r.URL.Query().Get("id")
				gotIDs = append(gotIDs, id)
				if id == tt.failID {
					http.Error(w, "server error", http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))

			var buf bytes.Buffer
			err := NewSubscription(WithService(svc), WithIds(tt.ids)).Delete(&buf)
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Errorf("Delete() error = %v, want containing %q", err, tt.wantErrSub)
				}
			} else if err != nil {
				t.Errorf("Delete() error = %v", err)
			}
			if !slices.Equal(gotIDs, tt.ids) {
				t.Errorf("Delete() got IDs = %v, want %v", gotIDs, tt.ids)
			}
			if !strings.Contains(buf.String(), tt.wantOutSub) {
				t.Errorf("Delete() output = %q, want containing %q", buf.String(), tt.wantOutSub)
			}
		})
	}
}
