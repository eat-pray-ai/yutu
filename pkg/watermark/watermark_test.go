// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package watermark

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewWatermark(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IWatermark
	}{
		{
			name: "with all options",
			opts: []Option{
				WithChannelId("channel123"),
				WithFile("/path/to/watermark.png"),
				WithInVideoPosition("topRight"),
				WithDurationMs(5000),
				WithOffsetMs(1000),
				WithOffsetType("offsetFromStart"),
				WithOBOCO("owner123"),
				WithService(svc),
			},
			want: &Watermark{
				Service:         svc,
				ChannelId:       "channel123",
				OBOCO:           "owner123",
				File:            "/path/to/watermark.png",
				InVideoPosition: "topRight",
				DurationMs:      5000,
				OffsetMs:        1000,
				OffsetType:      "offsetFromStart",
			},
		},
		{
			name: "with no options",
			want: &Watermark{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewWatermark(tt.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf("%s\nNewWatermark() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestWatermark_Set(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_watermark.jpg"), []byte("dummy image content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if got := r.URL.Query().Get("channelId"); got != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", got)
				}
				if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	w := NewWatermark(
		WithService(svc),
		WithChannelId("channel-id"),
		WithFile("test_watermark.jpg"),
		WithInVideoPosition("topRight"),
		WithDurationMs(5000),
		WithOffsetMs(1000),
		WithOffsetType("offsetFromStart"),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := w.Set(&buf); err != nil {
		t.Fatalf("Watermark.Set() error = %v", err)
	}
}

func TestWatermark_Unset(t *testing.T) {
	svc := common.NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if got := r.URL.Query().Get("channelId"); got != "channel-id" {
					t.Errorf("expected channelId=channel-id, got %s", got)
				}
				if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
				}
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	w := NewWatermark(
		WithService(svc),
		WithChannelId("channel-id"),
		WithOBOCO("owner-id"),
	)
	var buf bytes.Buffer
	if err := w.Unset(&buf); err != nil {
		t.Fatalf("Watermark.Unset() error = %v", err)
	}
}
