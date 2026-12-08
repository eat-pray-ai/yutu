// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package membershipsLevel

import (
	"io"
	"net/http"
	"reflect"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewMembershipsLevel(t *testing.T) {
	type args struct {
		opts []Option
	}

	svc := &youtube.Service{}

	tests := []struct {
		name string
		args args
		want IMembershipsLevel[youtube.MembershipsLevel]
	}{
		{
			name: "with all options",
			args: args{
				opts: []Option{
					WithParts([]string{"snippet"}),
					WithOutput("json"),
					WithService(svc),
				},
			},
			want: &MembershipsLevel{
				Service: svc,
				Parts:   []string{"snippet"},
				Output:  "json",
			},
		},
		{
			name: "with no options",
			args: args{
				opts: []Option{},
			},
			want: &MembershipsLevel{Fields: common.Fields{}},
		},
		{
			name: "with empty string values",
			args: args{
				opts: []Option{
					WithOutput(""),
				},
			},
			want: &MembershipsLevel{
				Output: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewMembershipsLevel(tt.args.opts...); !reflect.DeepEqual(
					got, tt.want,
				) {
					t.Errorf(
						"%s\nNewMembershipsLevel() = %v\nwant %v", tt.name, got, tt.want,
					)
				}
			},
		)
	}
}

func TestMembershipsLevel_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		handler http.HandlerFunc
		wantLen int
		wantErr bool
	}{
		{
			name: "get memberships levels",
			opts: []Option{
				WithParts([]string{"snippet"}),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Errorf("expected GET, got %s", r.Method)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(
					[]byte(`{
						"items": [
							{
								"id": "level-1",
								"snippet": {
									"levelDetails": {
										"displayName": "Level 1"
									}
								}
							}
						]
					}`),
				)
			},
			wantLen: 1,
			wantErr: false,
		},
		{
			name: "api error",
			opts: []Option{
				WithParts([]string{"snippet"}),
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(t, tt.handler)
				opts := append([]Option{WithService(svc)}, tt.opts...)
				m := NewMembershipsLevel(opts...)
				got, err := m.Get()
				if (err != nil) != tt.wantErr {
					t.Errorf(
						"MembershipsLevel.Get() error = %v, wantErr %v", err, tt.wantErr,
					)
					return
				}
				if len(got) != tt.wantLen {
					t.Errorf(
						"MembershipsLevel.Get() got length = %v, want %v", len(got), tt.wantLen,
					)
				}
			},
		)
	}
}

func TestMembershipsLevel_List(t *testing.T) {
	common.RunListTest(t, `{
			"items": [
				{
					"id": "level-1",
					"snippet": {
						"levelDetails": {
							"displayName": "Level 1"
						}
					}
				}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			m := NewMembershipsLevel(WithService(svc), WithOutput(output))
			return m.List
		},
	)
}
