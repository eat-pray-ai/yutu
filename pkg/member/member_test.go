// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package member

import (
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewMember(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IMember[youtube.Member]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithMemberChannelId("member123"),
				WithHasAccessToLevel("level1"),
				WithMaxResults(100),
				WithMode("all_current"),
				WithParts([]string{"snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Member{
				Service:          svc,
				Parts:            []string{"snippet"},
				Output:           "json",
				MaxResults:       100,
				MemberChannelId:  "member123",
				HasAccessToLevel: "level1",
				Mode:             "all_current",
			},
		},
		{
			name: "with no options",
			want: &Member{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewMember(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewMember() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestMember_Get(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("filterByMemberChannelId") != "channel-id" {
					t.Errorf("expected filterByMemberChannelId=channel-id, got %s", q.Get("filterByMemberChannelId"))
				}
				if q.Get("hasAccessToLevel") != "level-id" {
					t.Errorf("expected hasAccessToLevel=level-id, got %s", q.Get("hasAccessToLevel"))
				}
				if q.Get("mode") != "all_current" {
					t.Errorf("expected mode=all_current, got %s", q.Get("mode"))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{"items":[{"snippet":{"memberDetails":{"channelId":"channel-1","displayName":"Member 1"}}}]}`,
				)
			},
		),
	)

	m := NewMember(
		WithService(svc),
		WithMemberChannelId("channel-id"),
		WithHasAccessToLevel("level-id"),
		WithMode("all_current"),
		WithMaxResults(1),
	)
	got, err := m.Get()
	if err != nil {
		t.Fatalf("Member.Get() error = %v", err)
	}
	if len(got) != 1 {
		t.Errorf("Member.Get() got length = %d, want 1", len(got))
	}
}

func TestMember_List(t *testing.T) {
	mockResponse := `{
		"items": [
			{
				"snippet": {
					"memberDetails": {
						"channelId": "channel-1",
						"displayName": "Member 1"
					}
				}
			}
		]
	}`

	common.RunListTest(
		t, mockResponse,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			m := NewMember(
				WithService(svc),
				WithOutput(output),
				WithMaxResults(1),
			)
			return m.List
		},
	)
}
