// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package liveChatMessage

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

func TestNewLiveChatMessage(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ILiveChatMessage[youtube.LiveChatMessage]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"msg1", "msg2"}),
				WithLiveChatId("liveChat123"),
				WithMessageText("hello world"),
				WithStatus("closed"),
				WithMaxResults(50),
				WithParts([]string{"snippet", "id", "authorDetails"}),
				WithOutput("json"),
				WithService(svc),
				WithHl("en"),
			},
			want: &LiveChatMessage{
				Service:     svc,
				Parts:       []string{"snippet", "id", "authorDetails"},
				Output:      "json",
				MaxResults:  50,
				Ids:         []string{"msg1", "msg2"},
				Hl:          "en",
				LiveChatId:  "liveChat123",
				MessageText: "hello world",
				Status:      "closed",
			},
		},
		{
			name: "with no options",
			want: &LiveChatMessage{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewLiveChatMessage(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf(
						"%s\nNewLiveChatMessage() = %v\nwant %v", tt.name, got, tt.want,
					)
				}
			},
		)
	}
}

func TestLiveChatMessage_Get(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("liveChatId"); got != "live-chat-id" {
					t.Errorf("expected liveChatId=live-chat-id, got %s", got)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{"items":[{"id":"msg-1","snippet":{"liveChatId":"live-chat-id","type":"textMessageEvent","displayMessage":"Hello!"},"authorDetails":{"channelId":"channel-1","displayName":"User 1"}}]}`,
				)
			},
		),
	)

	m := NewLiveChatMessage(
		WithService(svc),
		WithLiveChatId("live-chat-id"),
		WithMaxResults(1),
	)
	got, err := m.Get()
	if err != nil {
		t.Fatalf("LiveChatMessage.Get() error = %v", err)
	}
	if len(got) != 1 {
		t.Errorf("LiveChatMessage.Get() got length = %d, want 1", len(got))
	}
}

func TestLiveChatMessage_List(t *testing.T) {
	mockResponse := `{
		"items": [
			{
				"id": "msg-1",
				"snippet": {
					"liveChatId": "live-chat-id",
					"type": "textMessageEvent",
					"displayMessage": "Hello!"
				},
				"authorDetails": {
					"channelId": "channel-1",
					"displayName": "User 1"
				}
			}
		]
	}`

	common.RunListTest(
		t, mockResponse,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			m := NewLiveChatMessage(
				WithService(svc),
				WithLiveChatId("live-chat-id"),
				WithOutput(output),
				WithMaxResults(1),
			)
			return m.List
		},
	)
}

func TestLiveChatMessage_Insert(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				var body struct {
					Snippet struct {
						LiveChatId         string `json:"liveChatId"`
						TextMessageDetails struct {
							MessageText string `json:"messageText"`
						} `json:"textMessageDetails"`
						Type string `json:"type"`
					} `json:"snippet"`
				}
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode request body: %v", err)
				}
				if body.Snippet.LiveChatId != "live-chat-id" || body.Snippet.TextMessageDetails.MessageText != "Hello, world!" || body.Snippet.Type != "textMessageEvent" {
					t.Errorf("unexpected snippet body: %+v", body.Snippet)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-msg-id"}`)
			},
		),
	)

	m := NewLiveChatMessage(
		WithService(svc),
		WithLiveChatId("live-chat-id"),
		WithMessageText("Hello, world!"),
		WithParts([]string{"snippet"}),
	)
	var buf bytes.Buffer
	if err := m.Insert(&buf); err != nil {
		t.Fatalf("LiveChatMessage.Insert() error = %v", err)
	}
}

func TestLiveChatMessage_Delete(t *testing.T) {
	tests := []struct {
		name        string
		ids         []string
		failID      string
		wantErrSub  string
		wantOutSub  string
	}{
		{
			name:       "single message",
			ids:        []string{"msg-id"},
			wantOutSub: "Live chat message msg-id deleted",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"msg-1", "msg-2"},
			failID:     "msg-1",
			wantErrSub: "delete live chat message",
			wantOutSub: "Live chat message msg-2 deleted",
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
			err := NewLiveChatMessage(WithService(svc), WithIds(tt.ids)).Delete(&buf)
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

func TestLiveChatMessage_Transition(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		failID     string
		wantErrSub string
		wantOutSub string
	}{
		{
			name:       "single message",
			ids:        []string{"msg-id"},
			wantOutSub: "Live chat message msg-id transitioned",
		},
		{
			name:       "continues after per-item error",
			ids:        []string{"msg-1", "msg-2"},
			failID:     "msg-1",
			wantErrSub: "transition live chat message",
			wantOutSub: "Live chat message msg-2 transitioned",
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
				if q.Get("status") != "closed" {
					t.Errorf("expected status=closed, got %s", q.Get("status"))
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
			err := NewLiveChatMessage(WithService(svc), WithIds(tt.ids), WithStatus("closed")).Transition(&buf)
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
