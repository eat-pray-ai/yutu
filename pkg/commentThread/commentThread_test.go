// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package commentThread

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewCommentThread(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ICommentThread[youtube.CommentThread]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"thread1", "thread2"}),
				WithAllThreadsRelatedToChannelId("relatedChannel123"),
				WithAuthorChannelId("author123"),
				WithChannelId("channel123"),
				WithMaxResults(100),
				WithModerationStatus("published"),
				WithOrder("time"),
				WithSearchTerms("test search"),
				WithTextFormat("html"),
				WithTextOriginal("This is a comment thread"),
				WithVideoId("video123"),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &CommentThread{
				Service:                      svc,
				Parts:                        []string{"id", "snippet"},
				Output:                       "json",
				Ids:                          []string{"thread1", "thread2"},
				MaxResults:                   100,
				ChannelId:                    "channel123",
				AllThreadsRelatedToChannelId: "relatedChannel123",
				AuthorChannelId:              "author123",
				ModerationStatus:             "published",
				Order:                        "time",
				SearchTerms:                  "test search",
				TextFormat:                   "html",
				TextOriginal:                 "This is a comment thread",
				VideoId:                      "video123",
			},
		},
		{
			name: "with no options",
			want: &CommentThread{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewCommentThread(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewCommentThread() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestCommentThread_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id",
			opts: []Option{WithIds([]string{"thread-id"}), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("id") != "thread-id" {
					t.Errorf("expected id=thread-id, got %s", r.URL.Query().Get("id"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by allThreadsRelatedToChannelId",
			opts: []Option{WithAllThreadsRelatedToChannelId("channel-id"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("allThreadsRelatedToChannelId") != "channel-id" {
					t.Errorf("expected allThreadsRelatedToChannelId=channel-id, got %s", r.URL.Query().Get("allThreadsRelatedToChannelId"))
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
		{
			name: "by channelId with filter options",
			opts: []Option{
				WithChannelId("channel-id"),
				WithModerationStatus("heldForReview"),
				WithOrder("relevance"),
				WithSearchTerms("search"),
				WithTextFormat("plainText"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("channelId") != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", q.Get("channelId"))
				}
				if q.Get("moderationStatus") != "heldForReview" {
					t.Errorf("expected moderationStatus=heldForReview, got %s", q.Get("moderationStatus"))
				}
				if q.Get("order") != "relevance" {
					t.Errorf("expected order=relevance, got %s", q.Get("order"))
				}
				if q.Get("searchTerms") != "search" {
					t.Errorf("expected searchTerms=search, got %s", q.Get("searchTerms"))
				}
				if q.Get("textFormat") != "plainText" {
					t.Errorf("expected textFormat=plainText, got %s", q.Get("textFormat"))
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
								w, `{"items":[{"id":"thread-1","snippet":{"topLevelComment":{"snippet":{"textDisplay":"Comment 1"}}}}]}`,
							)
						},
					),
				)

				c := NewCommentThread(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := c.Get()
				if err != nil {
					t.Fatalf("CommentThread.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("CommentThread.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestCommentThread_List(t *testing.T) {
	common.RunListTest(
		t,
		`{
			"items": [
				{
					"id": "thread-1",
					"snippet": {
						"topLevelComment": {
							"snippet": {
								"authorDisplayName": "User",
								"videoId": "video-1",
								"textDisplay": "Comment"
							}
						}
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			c := NewCommentThread(
				WithService(svc),
				WithOutput(output),
				WithIds([]string{"thread-1"}),
				WithMaxResults(1),
			)
			return c.List
		},
	)
}

func TestCommentThread_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				var body youtube.CommentThread
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				snip := body.Snippet.TopLevelComment.Snippet
				if body.Snippet.ChannelId != "channel-id" || snip.VideoId != "video-id" || snip.TextOriginal != "New comment" || snip.AuthorChannelId.Value != "author-id" {
					t.Errorf("unexpected comment thread body: %+v", body.Snippet)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-thread-id"}`)
			},
		),
	)

	c := NewCommentThread(
		WithService(svc),
		WithChannelId("channel-id"),
		WithVideoId("video-id"),
		WithTextOriginal("New comment"),
		WithAuthorChannelId("author-id"),
	)
	var buf bytes.Buffer
	if err := c.Insert(&buf); err != nil {
		t.Fatalf("CommentThread.Insert() error = %v", err)
	}
}
