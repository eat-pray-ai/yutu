// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package channel

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewChannel(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IChannel[youtube.Channel]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithCategoryId("category123"),
				WithForHandle("@testhandle"),
				WithForUsername("testuser"),
				WithHl("en"),
				WithIds([]string{"channel1", "channel2"}),
				WithFor("managedByMe"),
				WithMaxResults(100),
				WithOBOCO("owner123"),
				WithCountry(new("US")),
				WithDefaultLanguage(new("en")),
				WithDescription(new("Test channel description")),
				WithTitle("Test Channel"),
				WithParts([]string{"snippet", "contentDetails"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Channel{
				Service:         svc,
				Parts:           []string{"snippet", "contentDetails"},
				Output:          "json",
				Ids:             []string{"channel1", "channel2"},
				MaxResults:      100,
				Hl:              "en",
				OBOCO:           "owner123",
				CategoryId:      "category123",
				ForHandle:       "@testhandle",
				ForUsername:     "testuser",
				For:             "managedByMe",
				Country:         new("US"),
				DefaultLanguage: new("en"),
				Description:     new("Test channel description"),
				Title:           "Test Channel",
			},
		},
		{
			name: "with no options",
			want: &Channel{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewChannel(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewChannel() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestChannel_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by categoryId, hl, and onBehalfOfContentOwner",
			opts: []Option{
				WithCategoryId("category-id"),
				WithHl("en"),
				WithOBOCO("owner-id"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("categoryId") != "category-id" {
					t.Errorf("expected categoryId=category-id, got %s", q.Get("categoryId"))
				}
				if q.Get("hl") != "en" {
					t.Errorf("expected hl=en, got %s", q.Get("hl"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by forHandle",
			opts: []Option{WithForHandle("@handle"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("forHandle") != "@handle" {
					t.Errorf("expected forHandle=@handle, got %s", r.URL.Query().Get("forHandle"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by forUsername",
			opts: []Option{WithForUsername("username"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("forUsername") != "username" {
					t.Errorf("expected forUsername=username, got %s", r.URL.Query().Get("forUsername"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by id",
			opts: []Option{WithIds([]string{"id1", "id2"}), WithMaxResults(1)},
			verify: func(r *http.Request) {
				ids := r.URL.Query()["id"]
				if !slices.Equal(ids, []string{"id1,id2"}) && !slices.Equal(ids, []string{"id1", "id2"}) {
					t.Errorf("expected id1,id2, got %v", ids)
				}
			},
			wantLen: 1,
		},
		{
			name: "managedByMe",
			opts: []Option{WithFor("managedByMe"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("managedByMe") != "true" {
					t.Errorf("expected managedByMe=true, got %s", r.URL.Query().Get("managedByMe"))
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
								w, `{"items":[{"id":"channel-1","snippet":{"title":"Channel 1"}}]}`,
							)
						},
					),
				)

				c := NewChannel(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := c.Get()
				if err != nil {
					t.Fatalf("Channel.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Channel.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestChannel_List(t *testing.T) {
	common.RunListTest(
		t,
		`{"items": [{"id": "channel-1", "snippet": {"title": "Channel 1", "country": "US"}}]}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			c := NewChannel(
				WithService(svc),
				WithOutput(output),
				WithIds([]string{"channel-1"}),
				WithMaxResults(1),
			)
			return c.List
		},
	)
}

func TestChannel_Update(t *testing.T) {
	const existing = `{"items": [{"id": "channel-id", "brandingSettings": {"channel": {"title": "Old", "description": "keep me", "keywords": "old keep"}}}]}`

	tests := []struct {
		name string
		opts []Option
		want map[string]any // expected brandingSettings.channel fields; nil = absent
	}{
		{
			name: "update description, country and language, keep the rest",
			opts: []Option{WithDescription(new("New Description")), WithCountry(new("DE")), WithDefaultLanguage(new("en"))},
			want: map[string]any{"description": "New Description", "country": "DE", "defaultLanguage": "en", "title": "Old", "keywords": "old keep"},
		},
		{
			name: "update title",
			opts: []Option{WithTitle("New Title")},
			want: map[string]any{"title": "New Title", "description": "keep me"},
		},
		{
			name: "multi-word keywords are quoted",
			opts: []Option{WithKeywords([]string{"AI agents", "agent security", "MCP"})},
			want: map[string]any{"keywords": `"AI agents" "agent security" MCP`, "description": "keep me"},
		},
		{
			name: "single keyword",
			opts: []Option{WithKeywords([]string{"MCP"})},
			want: map[string]any{"keywords": "MCP", "description": "keep me"},
		},
		{
			name: "empty keywords clears them",
			opts: []Option{WithKeywords([]string{})},
			want: map[string]any{"keywords": nil, "description": "keep me"},
		},
		{
			name: "omitted keywords keeps existing",
			opts: []Option{WithDescription(new("x"))},
			want: map[string]any{"keywords": "old keep", "description": "x"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body map[string]any
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				// YouTube only accepts brandingSettings (not snippet) on channels.update.
				if got := r.URL.Query().Get("part"); got != "brandingSettings" {
					t.Errorf("%s part = %q, want brandingSettings", r.Method, got)
				}
				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(existing))
					return
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode PUT body: %v", err)
				}
				_, _ = w.Write([]byte(`{"id": "channel-id"}`))
			}))

			opts := append([]Option{WithService(svc), WithIds([]string{"channel-id"}), WithMaxResults(1)}, tt.opts...)
			if err := NewChannel(opts...).Update(&bytes.Buffer{}); err != nil {
				t.Fatalf("Channel.Update() error = %v", err)
			}
			if _, ok := body["snippet"]; ok {
				t.Error("PUT body must not send snippet")
			}
			ch := body["brandingSettings"].(map[string]any)["channel"].(map[string]any)
			for k, want := range tt.want {
				if ch[k] != want {
					t.Errorf("brandingSettings.channel.%s = %#v, want %#v", k, ch[k], want)
				}
			}
		})
	}
}
