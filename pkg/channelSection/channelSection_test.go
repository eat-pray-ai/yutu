// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package channelSection

import (
	"bytes"
	"io"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewChannelSection(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IChannelSection[youtube.ChannelSection]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"section1", "section2"}),
				WithChannelId("channel123"),
				WithHl("en"),
				WithMine(new(true)),
				WithOBOCO("owner123"),
				WithService(svc),
			},
			want: &ChannelSection{
				Service:   svc,
				Ids:       []string{"section1", "section2"},
				ChannelId: "channel123",
				Hl:        "en",
				OBOCO:     "owner123",
				Mine:      new(true),
			},
		},
		{
			name: "with no options",
			want: &ChannelSection{},
		},
		{
			name: "nil boolean option does not overwrite",
			opts: []Option{
				WithMine(new(false)),
				WithMine(nil),
			},
			want: &ChannelSection{Mine: new(false)},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewChannelSection(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf(
						"%s\nNewChannelSection() = %v\nwant %v", tt.name, got, tt.want,
					)
				}
			},
		)
	}
}

func TestChannelSection_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by channelId, hl, and onBehalfOfContentOwner",
			opts: []Option{
				WithChannelId("channel-id"),
				WithHl("en"),
				WithOBOCO("owner-id"),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("channelId") != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", q.Get("channelId"))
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
			name: "by id",
			opts: []Option{WithIds([]string{"id1", "id2"})},
			verify: func(r *http.Request) {
				ids := r.URL.Query()["id"]
				if !slices.Equal(ids, []string{"id1,id2"}) && !slices.Equal(ids, []string{"id1", "id2"}) {
					t.Errorf("expected id1,id2, got %v", ids)
				}
			},
			wantLen: 1,
		},
		{
			name: "mine",
			opts: []Option{WithMine(new(true))},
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
								w, `{"items":[{"id":"section-1","snippet":{"title":"Section 1"}}]}`,
							)
						},
					),
				)

				cs := NewChannelSection(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := cs.Get()
				if err != nil {
					t.Fatalf("ChannelSection.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("ChannelSection.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestChannelSection_List(t *testing.T) {
	common.RunListTest(t, `{
			"items": [
				{
					"id": "section-1",
					"snippet": {
						"channelId": "channel-1",
						"title": "Section 1"
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			cs := NewChannelSection(WithService(svc), WithOutput(output), WithChannelId("channel-1"))
			return cs.List
		},
	)
}

func TestChannelSection_Delete(t *testing.T) {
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

	cs := NewChannelSection(
		WithService(svc),
		WithIds([]string{"section-id"}),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := cs.Delete(&buf); err != nil {
		t.Fatalf("ChannelSection.Delete() error = %v", err)
	}
}
