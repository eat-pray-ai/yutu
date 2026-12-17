// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package superChatEvent

import (
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewSuperChatEvent(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ISuperChatEvent[youtube.SuperChatEvent]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithHl("en"),
				WithMaxResults(50),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &SuperChatEvent{
				Service:    svc,
				Parts:      []string{"id", "snippet"},
				Output:     "json",
				Hl:         "en",
				MaxResults: 50,
			},
		},
		{
			name: "with no options",
			want: &SuperChatEvent{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewSuperChatEvent(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf(
						"%s\nNewSuperChatEvent() = %v\nwant %v", tt.name, got, tt.want,
					)
				}
			},
		)
	}
}

func TestSuperChatEvent_Get(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("hl") != "ja" {
					t.Errorf("expected hl=ja, got %s", r.URL.Query().Get("hl"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{"items":[{"id":"event-1","snippet":{"displayString":"¥500"}}]}`,
				)
			},
		),
	)

	s := NewSuperChatEvent(WithService(svc), WithHl("ja"), WithMaxResults(1))
	got, err := s.Get()
	if err != nil {
		t.Fatalf("SuperChatEvent.Get() error = %v", err)
	}
	if len(got) != 1 {
		t.Errorf("SuperChatEvent.Get() got length = %d, want 1", len(got))
	}
}

func TestSuperChatEvent_List(t *testing.T) {
	common.RunListTest(t, `{
			"items": [
				{
					"id": "event-1",
					"snippet": {
						"displayString": "¥500",
						"commentText": "Hello",
						"supporterDetails": {
							"displayName": "User"
						}
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			s := NewSuperChatEvent(WithService(svc), WithOutput(output), WithMaxResults(1))
			return s.List
		},
	)
}
