// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package channelBanner

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewChannelBanner(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IChannelBanner
	}{
		{
			name: "with all options",
			opts: []Option{
				WithChannelId("channel123"),
				WithFile("/path/to/banner.jpg"),
				WithOBOCO("owner123"),
				WithOBOCOC("ownerChannel123"),
				WithOutput("json"),
				WithService(svc),
			},
			want: &ChannelBanner{
				Output:    "json",
				Service:   svc,
				ChannelId: "channel123",
				OBOCO:     "owner123",
				File:      "/path/to/banner.jpg",
				OBOCOC:    "ownerChannel123",
			},
		},
		{
			name: "with no options",
			want: &ChannelBanner{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewChannelBanner(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewChannelBanner() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestChannelBanner_Insert(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_banner.jpg"), []byte("dummy image content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	okHandler := func(verify func(*http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if verify != nil {
				verify(r)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"url": "https://example.com/banner.jpg"}`)
		}
	}

	tests := []struct {
		name    string
		opts    []Option
		handler http.HandlerFunc
		wantErr bool
	}{
		{
			name: "insert channel banner with options",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOBOCO("owner-id"),
				WithOBOCOC("owner-channel-id"),
			},
			handler: okHandler(func(r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				if q.Get("channelId") != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", q.Get("channelId"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				if q.Get("onBehalfOfContentOwnerChannel") != "owner-channel-id" {
					t.Errorf("expected onBehalfOfContentOwnerChannel=owner-channel-id, got %s", q.Get("onBehalfOfContentOwnerChannel"))
				}
			}),
		},
		{
			name: "file open error",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("non_existent.jpg"),
			},
			handler: okHandler(nil),
			wantErr: true,
		},
		{
			name: "api error",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(t, tt.handler)
				opts := append([]Option{WithService(svc)}, tt.opts...)
				cb := NewChannelBanner(opts...)
				var buf bytes.Buffer
				err := cb.Insert(&buf)
				if (err != nil) != tt.wantErr {
					t.Fatalf(
						"ChannelBanner.Insert() error = %v, wantErr %v", err, tt.wantErr,
					)
				}
				if !tt.wantErr && buf.Len() == 0 {
					t.Error("expected output, got empty")
				}
			},
		)
	}
}
