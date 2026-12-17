// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package comment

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

func TestNewComment(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IComment[youtube.Comment]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"comment1", "comment2"}),
				WithAuthorChannelId("author123"),
				WithCanRate(new(true)),
				WithChannelId("channel123"),
				WithMaxResults(50),
				WithParentId("parent123"),
				WithTextFormat("html"),
				WithTextOriginal("This is a comment"),
				WithModerationStatus("published"),
				WithBanAuthor(new(true)),
				WithVideoId("video123"),
				WithViewerRating("like"),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Comment{
				Service:          svc,
				Parts:            []string{"id", "snippet"},
				Output:           "json",
				Ids:              []string{"comment1", "comment2"},
				MaxResults:       50,
				ChannelId:        "channel123",
				AuthorChannelId:  "author123",
				CanRate:          new(true),
				ParentId:         "parent123",
				TextFormat:       "html",
				TextOriginal:     "This is a comment",
				ModerationStatus: "published",
				BanAuthor:        new(true),
				VideoId:          "video123",
				ViewerRating:     "like",
			},
		},
		{
			name: "with no options",
			want: &Comment{},
		},
		{
			name: "nil boolean options do not overwrite",
			opts: []Option{
				WithCanRate(new(false)),
				WithBanAuthor(new(false)),
				WithCanRate(nil),
				WithBanAuthor(nil),
			},
			want: &Comment{
				CanRate:   new(false),
				BanAuthor: new(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewComment(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewComment() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestComment_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id and textFormat",
			opts: []Option{
				WithIds([]string{"comment-id"}),
				WithTextFormat("plainText"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("id") != "comment-id" {
					t.Errorf("expected id=comment-id, got %s", q.Get("id"))
				}
				if q.Get("textFormat") != "plainText" {
					t.Errorf("expected textFormat=plainText, got %s", q.Get("textFormat"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by parentId",
			opts: []Option{WithParentId("parent-id"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("parentId") != "parent-id" {
					t.Errorf("expected parentId=parent-id, got %s", r.URL.Query().Get("parentId"))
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
								w, `{"items":[{"id":"comment-1","snippet":{"textOriginal":"Comment 1"}}]}`,
							)
						},
					),
				)

				c := NewComment(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := c.Get()
				if err != nil {
					t.Fatalf("Comment.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Comment.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestComment_List(t *testing.T) {
	common.RunListTest(
		t,
		`{
			"items": [
				{
					"id": "comment-1",
					"snippet": {
						"authorDisplayName": "User",
						"videoId": "video-1",
						"textDisplay": "Comment"
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			c := NewComment(
				WithService(svc),
				WithOutput(output),
				WithIds([]string{"comment-1"}),
				WithMaxResults(1),
			)
			return c.List
		},
	)
}

func TestComment_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				var body youtube.Comment
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				if body.Snippet == nil || body.Snippet.ParentId != "parent-id" || body.Snippet.TextOriginal != "New comment" || body.Snippet.AuthorChannelId.Value != "author-id" || body.Snippet.ChannelId != "channel-id" || body.Snippet.VideoId != "video-id" || !body.Snippet.CanRate {
					t.Errorf("unexpected comment body: %+v", body.Snippet)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-comment-id"}`)
			},
		),
	)

	c := NewComment(
		WithService(svc),
		WithParentId("parent-id"),
		WithTextOriginal("New comment"),
		WithAuthorChannelId("author-id"),
		WithChannelId("channel-id"),
		WithVideoId("video-id"),
		WithCanRate(new(true)),
	)
	var buf bytes.Buffer
	if err := c.Insert(&buf); err != nil {
		t.Fatalf("Comment.Insert() error = %v", err)
	}
}

func TestComment_Update(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"comment-id","snippet":{"textOriginal":"Old Text"}}]}`)
					return
				}
				if r.Method != http.MethodPut {
					t.Errorf("unexpected method %s", r.Method)
				}
				if got := r.URL.Query().Get("part"); got != "snippet" {
					t.Errorf("expected part=snippet, got %s", got)
				}
				var body youtube.Comment
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Snippet.TextOriginal != "Updated text" || !body.Snippet.CanRate || body.Snippet.ViewerRating != "like" {
					t.Errorf("unexpected update body: %+v", body.Snippet)
				}
				_, _ = io.WriteString(w, `{"id":"comment-id","snippet":{"textOriginal":"Updated text"}}`)
			},
		),
	)

	c := NewComment(
		WithService(svc),
		WithIds([]string{"comment-id"}),
		WithTextOriginal("Updated text"),
		WithCanRate(new(true)),
		WithViewerRating("like"),
		WithMaxResults(1),
	)
	var buf bytes.Buffer
	if err := c.Update(&buf); err != nil {
		t.Fatalf("Comment.Update() error = %v", err)
	}
}

func TestComment_Delete(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	c := NewComment(WithService(svc), WithIds([]string{"comment-id"}))
	var buf bytes.Buffer
	if err := c.Delete(&buf); err != nil {
		t.Fatalf("Comment.Delete() error = %v", err)
	}
}

func TestComment_MarkAsSpam(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if got := r.URL.Query().Get("id"); got != "comment-id" {
					t.Errorf("expected id=comment-id, got %s", got)
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	c := NewComment(WithService(svc), WithIds([]string{"comment-id"}))
	var buf bytes.Buffer
	if err := c.MarkAsSpam(&buf); err != nil {
		t.Fatalf("Comment.MarkAsSpam() error = %v", err)
	}
}

func TestComment_SetModerationStatus(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("id") != "comment-id" {
					t.Errorf("expected id=comment-id, got %s", q.Get("id"))
				}
				if q.Get("moderationStatus") != "published" {
					t.Errorf("expected moderationStatus=published, got %s", q.Get("moderationStatus"))
				}
				if q.Get("banAuthor") != "true" {
					t.Errorf("expected banAuthor=true, got %s", q.Get("banAuthor"))
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	c := NewComment(
		WithService(svc),
		WithIds([]string{"comment-id"}),
		WithModerationStatus("published"),
		WithBanAuthor(new(true)),
	)
	var buf bytes.Buffer
	if err := c.SetModerationStatus(&buf); err != nil {
		t.Fatalf("Comment.SetModerationStatus() error = %v", err)
	}
}
