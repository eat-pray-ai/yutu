// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package videoTrainability

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewVideoTrainability(t *testing.T) {
	type args struct {
		opts []Option
	}

	svc := &youtube.Service{}

	tests := []struct {
		name string
		args args
		want IVideoTrainability[youtube.VideoTrainability]
	}{
		{
			name: "with all options",
			args: args{
				opts: []Option{
					WithVideoId("vid-123"),
					WithOutput("json"),
					WithService(svc),
				},
			},
			want: &VideoTrainability{
				Output:  "json",
				Service: svc,
				VideoId: "vid-123",
			},
		},
		{
			name: "with no options",
			args: args{
				opts: []Option{},
			},
			want: &VideoTrainability{Fields: common.Fields{}},
		},
		{
			name: "with empty string values",
			args: args{
				opts: []Option{
					WithVideoId(""),
					WithOutput(""),
				},
			},
			want: &VideoTrainability{
				Output:  "",
				VideoId: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewVideoTrainability(tt.args.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf(
						"%s\nNewVideoTrainability() = %v\nwant %v", tt.name, got, tt.want,
					)
				}
			},
		)
	}
}

func TestVideoTrainability_Get(t *testing.T) {
	tests := []struct {
		name        string
		videoId     string
		statusCode  int
		response    string
		wantVideoId string
		wantErr     bool
		errContains string
	}{
		{
			name:       "get video trainability",
			videoId:    "vid-123",
			statusCode: http.StatusOK,
			response: `{
				"kind": "youtube#videoTrainability",
				"etag": "test-etag",
				"videoId": "vid-123",
				"permitted": ["all"]
			}`,
			wantVideoId: "vid-123",
			wantErr:     false,
		},
		{
			name:        "api error",
			videoId:     "nonexistent",
			statusCode:  http.StatusNotFound,
			response:    `{"error": {"code": 404, "message": "Video not found"}}`,
			wantErr:     true,
			errContains: "failed to get video trainability",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if r.URL.Query().Get("id") != tt.videoId {
								t.Errorf(
									"expected id=%s, got %s", tt.videoId, r.URL.Query().Get("id"),
								)
							}
							w.Header().Set("Content-Type", "application/json")
							w.WriteHeader(tt.statusCode)
							_, _ = w.Write([]byte(tt.response))
						},
					),
				)

				vt := NewVideoTrainability(
					WithVideoId(tt.videoId),
					WithService(svc),
				)

				got, err := vt.Get()
				if (err != nil) != tt.wantErr {
					t.Fatalf("VideoTrainability.Get() error = %v, wantErr %v", err, tt.wantErr)
				}
				if tt.wantErr {
					if tt.errContains != "" && !strings.Contains(err.Error(), tt.errContains) {
						t.Errorf(
							"VideoTrainability.Get() error = %q, want containing %q",
							err.Error(), tt.errContains,
						)
					}
					return
				}
				if got.VideoId != tt.wantVideoId {
					t.Errorf(
						"VideoTrainability.Get() videoId = %q, want %q",
						got.VideoId, tt.wantVideoId,
					)
				}
			},
		)
	}
}

func TestVideoTrainability_List(t *testing.T) {
	common.RunListTest(
		t, `{
			"kind": "youtube#videoTrainability",
			"etag": "test-etag",
			"videoId": "vid-123",
			"permitted": ["partnerA", "partnerB"]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			vt := NewVideoTrainability(
				WithVideoId("vid-123"),
				WithOutput(output),
				WithService(svc),
			)
			return vt.List
		},
	)
}
