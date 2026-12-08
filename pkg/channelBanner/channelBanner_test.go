// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package channelBanner

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewChannelBanner(t *testing.T) {
	svc := &youtube.Service{}
	type args struct {
		opts []Option
	}

	tests := []struct {
		name string
		args args
		want IChannelBanner
	}{
		{
			name: "with all options",
			args: args{
				opts: []Option{
					WithChannelId("channel123"),
					WithFile("/path/to/banner.jpg"),
					WithOBOCO("owner123"),
					WithOBOCOC("ownerChannel123"),
					WithOutput("json"),
					WithService(svc),
				},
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
			args: args{
				opts: []Option{},
			},
			want: &ChannelBanner{Fields: common.Fields{}},
		},
		{
			name: "with empty string values",
			args: args{
				opts: []Option{
					WithChannelId(""),
					WithFile(""),
					WithOBOCO(""),
					WithOBOCOC(""),
					WithOutput(""),
				},
			},
			want: &ChannelBanner{
				Output:    "",
				ChannelId: "",
				OBOCO:     "",
				File:      "",
				OBOCOC:    "",
			},
		},
		{
			name: "with partial options",
			args: args{
				opts: []Option{
					WithChannelId("partialChannel"),
					WithFile("/partial/banner.png"),
					WithOutput("yaml"),
				},
			},
			want: &ChannelBanner{
				Output:    "yaml",
				ChannelId: "partialChannel",
				File:      "/partial/banner.png",
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewChannelBanner(tt.args.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewChannelBanner() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestChannelBanner_Insert(t *testing.T) {
	tmpDir := t.TempDir()
	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := pkg.Root
	pkg.Root = root
	t.Cleanup(func() {
		pkg.Root = oldRoot
		_ = root.Close()
	})

	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_banner.jpg"), []byte("dummy image content"), 0644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	okHandler := func(verify func(*http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if verify != nil {
				verify(r)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"url": "https://example.com/banner.jpg"}`))
		}
	}

	tests := []struct {
		name        string
		opts        []Option
		handler     http.HandlerFunc
		wantErr     bool
		expectEmpty bool
	}{
		{
			name: "insert channel banner",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
			},
			handler: okHandler(func(r *http.Request) {
				if r.Method != "POST" {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if r.URL.Query().Get("channelId") != "channel-id" {
					t.Errorf(
						"expected channelId=channel-id, got %s",
						r.URL.Query().Get("channelId"),
					)
				}
			}),
		},
		{
			name: "insert channel banner with onBehalfOfContentOwner",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOBOCO("owner-id"),
			},
			handler: okHandler(func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf(
						"expected onBehalfOfContentOwner=owner-id, got %s",
						r.URL.Query().Get("onBehalfOfContentOwner"),
					)
				}
			}),
		},
		{
			name: "insert channel banner with onBehalfOfContentOwnerChannel",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOBOCOC("channel-id"),
			},
			handler: okHandler(func(r *http.Request) {
				if r.URL.Query().Get("onBehalfOfContentOwnerChannel") != "channel-id" {
					t.Errorf(
						"expected onBehalfOfContentOwnerChannel=channel-id, got %s",
						r.URL.Query().Get("onBehalfOfContentOwnerChannel"),
					)
				}
			}),
		},
		{
			name: "insert json output",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOutput("json"),
			},
			handler: okHandler(nil),
		},
		{
			name: "insert yaml output",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOutput("yaml"),
			},
			handler: okHandler(nil),
		},
		{
			name: "insert silent output",
			opts: []Option{
				WithChannelId("channel-id"),
				WithFile("test_banner.jpg"),
				WithOutput("silent"),
			},
			handler:     okHandler(nil),
			expectEmpty: true,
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
					t.Errorf(
						"ChannelBanner.Insert() error = %v, wantErr %v", err, tt.wantErr,
					)
					return
				}
				if tt.wantErr {
					return
				}
				if tt.expectEmpty && buf.Len() > 0 {
					t.Errorf("expected empty output, got %s", buf.String())
				}
				if !tt.expectEmpty && buf.Len() == 0 {
					t.Error("expected output, got empty")
				}
			},
		)
	}
}
