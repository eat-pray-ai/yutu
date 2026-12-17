// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package activity

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewActivity(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IActivity[youtube.Activity]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithChannelId("test-channel-123"),
				WithFor("mine"),
				WithMaxResults(50),
				WithPublishedAfter("2024-01-01T00:00:00Z"),
				WithPublishedBefore("2024-12-31T23:59:59Z"),
				WithRegionCode("US"),
				WithService(svc),
			},
			want: &Activity{
				Service:         svc,
				ChannelId:       "test-channel-123",
				MaxResults:      50,
				For:             "mine",
				PublishedAfter:  "2024-01-01T00:00:00Z",
				PublishedBefore: "2024-12-31T23:59:59Z",
				RegionCode:      "US",
			},
		},
		{
			name: "with no options",
			want: &Activity{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewActivity(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewActivity() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestActivity_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "with channelId, date range, and regionCode",
			opts: []Option{
				WithChannelId("channel-id"),
				WithPublishedAfter("2024-01-01T00:00:00Z"),
				WithPublishedBefore("2024-12-31T23:59:59Z"),
				WithRegionCode("US"),
				WithMaxResults(2),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				if q.Get("channelId") != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", q.Get("channelId"))
				}
				if q.Get("publishedAfter") != "2024-01-01T00:00:00Z" {
					t.Errorf("expected publishedAfter=2024-01-01T00:00:00Z, got %s", q.Get("publishedAfter"))
				}
				if q.Get("publishedBefore") != "2024-12-31T23:59:59Z" {
					t.Errorf("expected publishedBefore=2024-12-31T23:59:59Z, got %s", q.Get("publishedBefore"))
				}
				if q.Get("regionCode") != "US" {
					t.Errorf("expected regionCode=US, got %s", q.Get("regionCode"))
				}
			},
			wantLen: 2,
		},
		{
			name: "with home",
			opts: []Option{WithFor("home"), WithMaxResults(2)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("home") != "true" {
					t.Errorf("expected home=true, got %s", r.URL.Query().Get("home"))
				}
			},
			wantLen: 2,
		},
		{
			name: "with mine",
			opts: []Option{WithFor("mine"), WithMaxResults(2)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("mine") != "true" {
					t.Errorf("expected mine=true, got %s", r.URL.Query().Get("mine"))
				}
			},
			wantLen: 2,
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
								w, `{"items":[{"id":"1","snippet":{"title":"A1"}},{"id":"2","snippet":{"title":"A2"}}]}`,
							)
						},
					),
				)

				a := NewActivity(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := a.Get()
				if err != nil {
					t.Fatalf("Activity.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Activity.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestActivity_List(t *testing.T) {
	common.RunListTest(
		t,
		`{"items": [{"id": "activity-1", "snippet": {"title": "Activity 1", "type": "upload", "publishedAt": "2024-01-01T00:00:00Z"}}], "nextPageToken": ""}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			a := NewActivity(
				WithService(svc),
				WithOutput(output),
				WithChannelId("channel-id"),
			)
			return a.List
		},
	)
}

func TestActivity_List_ReturnsFetchAndPrintErrors(t *testing.T) {
	writeErr := errors.New("write failed")
	requestCount := 0
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				requestCount++
				w.Header().Set("Content-Type", "application/json")
				if requestCount == 1 {
					_, _ = io.WriteString(
						w, `{
							"items": [{"id": "activity-1", "snippet": {"title": "Activity 1", "type": "upload", "publishedAt": "2024-01-01T00:00:00Z"}}],
							"nextPageToken": "next-page"
						}`,
					)
					return
				}
				http.Error(w, "server error", http.StatusInternalServerError)
			},
		),
	)

	a := NewActivity(
		WithService(svc),
		WithOutput("table"),
		WithMaxResults(22),
	)

	err := a.List(common.ErrWriter{Err: writeErr})
	if err == nil || !strings.Contains(err.Error(), "get activity") {
		t.Errorf("Activity.List() error = %v, want error containing %q", err, "get activity")
	}
	if !errors.Is(err, writeErr) {
		t.Errorf("Activity.List() error = %v, want write failed", err)
	}
}
