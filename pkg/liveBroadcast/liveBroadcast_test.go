// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package liveBroadcast

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewLiveBroadcast(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ILiveBroadcast[youtube.LiveBroadcast]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"broadcast1", "broadcast2"}),
				WithTitle("Test Broadcast"),
				WithDescription(new("A test broadcast")),
				WithMine(new(true)),
				WithBroadcastStatus("active"),
				WithBroadcastType("event"),
				WithPrivacyStatus("public"),
				WithScheduledStartTime("2026-01-01T00:00:00Z"),
				WithScheduledEndTime("2026-01-01T01:00:00Z"),
				WithStreamId("stream123"),
				WithCueType("cueTypeAd"),
				WithCueDurationSecs(30),
				WithCueInsertionOffsetMs(5000),
				WithCueWalltimeMs(1234567890),
				WithMaxResults(50),
				WithParts([]string{"snippet", "status", "contentDetails"}),
				WithOutput("json"),
				WithService(svc),
				WithOBOCO("owner123"),
				WithOBOCOC("channel123"),
			},
			want: &LiveBroadcast{
				Service:              svc,
				Parts:                []string{"snippet", "status", "contentDetails"},
				Output:               "json",
				MaxResults:           50,
				Ids:                  []string{"broadcast1", "broadcast2"},
				OBOCO:                "owner123",
				Title:                "Test Broadcast",
				Description:          new("A test broadcast"),
				Mine:                 new(true),
				BroadcastStatus:      "active",
				BroadcastType:        "event",
				PrivacyStatus:        "public",
				ScheduledStartTime:   "2026-01-01T00:00:00Z",
				ScheduledEndTime:     "2026-01-01T01:00:00Z",
				StreamId:             "stream123",
				CueType:              "cueTypeAd",
				CueDurationSecs:      30,
				CueInsertionOffsetMs: 5000,
				CueWalltimeMs:        1234567890,
				OBOCOC:               "channel123",
			},
		},
		{
			name: "with no options",
			want: &LiveBroadcast{},
		},
		{
			name: "nil boolean option does not overwrite",
			opts: []Option{
				WithMine(new(false)),
				WithMine(nil),
			},
			want: &LiveBroadcast{Mine: new(false)},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewLiveBroadcast(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewLiveBroadcast() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestLiveBroadcast_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id",
			opts: []Option{WithIds([]string{"broadcast-1"}), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("id") != "broadcast-1" {
					t.Errorf("expected id=broadcast-1, got %s", r.URL.Query().Get("id"))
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
		{
			name: "with broadcastStatus filter",
			opts: []Option{WithBroadcastStatus("active"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("broadcastStatus") != "active" {
					t.Errorf("expected broadcastStatus=active, got %s", r.URL.Query().Get("broadcastStatus"))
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
								w, `{"items":[{"id":"broadcast-1","snippet":{"title":"Test Broadcast","description":"A test broadcast"},"status":{"lifeCycleStatus":"ready","privacyStatus":"public"}}]}`,
							)
						},
					),
				)

				b := NewLiveBroadcast(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := b.Get()
				if err != nil {
					t.Fatalf("LiveBroadcast.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("LiveBroadcast.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestLiveBroadcast_List(t *testing.T) {
	mockResponse := `{
		"items": [
			{
				"id": "broadcast-1",
				"snippet": {
					"title": "Test Broadcast",
					"description": "A test broadcast"
				},
				"status": {
					"lifeCycleStatus": "ready",
					"privacyStatus": "public"
				}
			}
		]
	}`

	common.RunListTest(
		t, mockResponse,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			b := NewLiveBroadcast(
				WithService(svc),
				WithMine(new(true)),
				WithOutput(output),
				WithMaxResults(1),
			)
			return b.List
		},
	)
}

func TestLiveBroadcast_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				var body struct {
					Snippet struct {
						Title              string `json:"title"`
						Description        string `json:"description"`
						ScheduledStartTime string `json:"scheduledStartTime"`
						ScheduledEndTime   string `json:"scheduledEndTime"`
					} `json:"snippet"`
					Status struct {
						PrivacyStatus string `json:"privacyStatus"`
					} `json:"status"`
				}
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				if body.Snippet.Title != "New Broadcast" || body.Snippet.Description != "A new live broadcast" || body.Status.PrivacyStatus != "public" {
					t.Errorf("unexpected broadcast body: %+v", body)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-broadcast-id"}`)
			},
		),
	)

	b := NewLiveBroadcast(
		WithService(svc),
		WithTitle("New Broadcast"),
		WithDescription(new("A new live broadcast")),
		WithPrivacyStatus("public"),
		WithScheduledStartTime("2026-01-01T00:00:00Z"),
		WithScheduledEndTime("2026-01-01T01:00:00Z"),
		WithParts([]string{"snippet", "status"}),
	)
	var buf bytes.Buffer
	if err := b.Insert(&buf); err != nil {
		t.Fatalf("LiveBroadcast.Insert() error = %v", err)
	}
}

func TestLiveBroadcast_Update(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(
						w, `{"items":[{"id":"broadcast-1","snippet":{"title":"Old Broadcast","description":"Old description","scheduledStartTime":"2026-01-01T00:00:00Z","scheduledEndTime":"2026-01-01T01:00:00Z"},"status":{"privacyStatus":"public","lifeCycleStatus":"ready"}}]}`,
					)
					return
				}
				_, _ = io.WriteString(w, `{"id":"broadcast-1"}`)
			},
		),
	)

	b := NewLiveBroadcast(
		WithService(svc),
		WithIds([]string{"broadcast-1"}),
		WithTitle("Updated Broadcast"),
		WithDescription(new("Updated description")),
		WithMaxResults(1),
	)
	var buf bytes.Buffer
	if err := b.Update(&buf); err != nil {
		t.Fatalf("LiveBroadcast.Update() error = %v", err)
	}
}

func TestLiveBroadcast_Delete(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single broadcast",
			ids:        []string{"broadcast-id"},
			wantOutSub: "Live broadcast broadcast-id deleted",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"broadcast-1", "broadcast-2"},
			failID:     "broadcast-1",
			wantErrSub: "delete live broadcast",
			wantOutSub: "Live broadcast broadcast-2 deleted",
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
			err := NewLiveBroadcast(WithService(svc), WithIds(tt.ids)).Delete(&buf)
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

func TestLiveBroadcast_Bind(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single broadcast",
			ids:        []string{"broadcast-id"},
			wantOutSub: "Live broadcast broadcast-id bound",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"broadcast-1", "broadcast-2"},
			failID:     "broadcast-1",
			wantErrSub: "bind live broadcast",
			wantOutSub: "Live broadcast broadcast-2 bound",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotIDs []string
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("streamId") != "stream-id" {
					t.Errorf("expected streamId=stream-id, got %s", q.Get("streamId"))
				}
				id := q.Get("id")
				gotIDs = append(gotIDs, id)
				if id == tt.failID {
					http.Error(w, "server error", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"`+id+`"}`)
			}))

			var buf bytes.Buffer
			err := NewLiveBroadcast(
				WithService(svc),
				WithIds(tt.ids),
				WithStreamId("stream-id"),
				WithParts([]string{"id", "snippet", "contentDetails", "status"}),
			).Bind(&buf)
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Errorf("Bind() error = %v, want containing %q", err, tt.wantErrSub)
				}
			} else if err != nil {
				t.Errorf("Bind() error = %v", err)
			}
			if !slices.Equal(gotIDs, tt.ids) {
				t.Errorf("Bind() got IDs = %v, want %v", gotIDs, tt.ids)
			}
			if !strings.Contains(buf.String(), tt.wantOutSub) {
				t.Errorf("Bind() output = %q, want containing %q", buf.String(), tt.wantOutSub)
			}
		})
	}
}

func TestLiveBroadcast_Transition(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single broadcast",
			ids:        []string{"broadcast-id"},
			wantOutSub: "Live broadcast broadcast-id transitioned",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"broadcast-1", "broadcast-2"},
			failID:     "broadcast-1",
			wantErrSub: "transition live broadcast",
			wantOutSub: "Live broadcast broadcast-2 transitioned",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotIDs []string
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("broadcastStatus") != "live" {
					t.Errorf("expected broadcastStatus=live, got %s", q.Get("broadcastStatus"))
				}
				id := q.Get("id")
				gotIDs = append(gotIDs, id)
				if id == tt.failID {
					http.Error(w, "server error", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"`+id+`"}`)
			}))

			var buf bytes.Buffer
			err := NewLiveBroadcast(
				WithService(svc),
				WithIds(tt.ids),
				WithBroadcastStatus("live"),
				WithParts([]string{"id", "snippet", "status"}),
			).Transition(&buf)
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Errorf("Transition() error = %v, want containing %q", err, tt.wantErrSub)
				}
			} else if err != nil {
				t.Errorf("Transition() error = %v", err)
			}
			if !slices.Equal(gotIDs, tt.ids) {
				t.Errorf("Transition() got IDs = %v, want %v", gotIDs, tt.ids)
			}
			if !strings.Contains(buf.String(), tt.wantOutSub) {
				t.Errorf("Transition() output = %q, want containing %q", buf.String(), tt.wantOutSub)
			}
		})
	}
}

func TestLiveBroadcast_InsertCuepoint(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single broadcast",
			ids:        []string{"broadcast-id"},
			wantOutSub: "Cuepoint inserted for broadcast broadcast-id",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"broadcast-1", "broadcast-2"},
			failID:     "broadcast-1",
			wantErrSub: "insert cuepoint",
			wantOutSub: "Cuepoint inserted for broadcast broadcast-2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotIDs []string
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				id := r.URL.Query().Get("id")
				gotIDs = append(gotIDs, id)
				var body struct {
					CueType      string `json:"cueType"`
					DurationSecs int64  `json:"durationSecs"`
				}
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				if body.CueType != "cueTypeAd" || body.DurationSecs != 30 {
					t.Errorf("unexpected cuepoint body: %+v", body)
				}
				if id == tt.failID {
					http.Error(w, "server error", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"cuepoint-id"}`)
			}))

			var buf bytes.Buffer
			err := NewLiveBroadcast(
				WithService(svc),
				WithIds(tt.ids),
				WithCueType("cueTypeAd"),
				WithCueDurationSecs(30),
				WithCueInsertionOffsetMs(5000),
			).InsertCuepoint(&buf)
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Errorf("InsertCuepoint() error = %v, want containing %q", err, tt.wantErrSub)
				}
			} else if err != nil {
				t.Errorf("InsertCuepoint() error = %v", err)
			}
			if !slices.Equal(gotIDs, tt.ids) {
				t.Errorf("InsertCuepoint() got IDs = %v, want %v", gotIDs, tt.ids)
			}
			if !strings.Contains(buf.String(), tt.wantOutSub) {
				t.Errorf("InsertCuepoint() output = %q, want containing %q", buf.String(), tt.wantOutSub)
			}
		})
	}
}
