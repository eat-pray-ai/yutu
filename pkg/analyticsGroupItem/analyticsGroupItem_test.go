// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtubeanalytics/v2"
)

func TestNewAnalyticsGroupItem(t *testing.T) {
	svc := &youtubeanalytics.Service{}

	tests := []struct {
		name string
		opts []Option
		want IAnalyticsGroupItem
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"item1"}),
				WithGroupId("grp1"),
				WithResourceId("vid1"),
				WithResourceKind("youtube#video"),
				WithMaxResults(5),
				WithOBOCO("owner1"),
				WithOutput("json"),
				WithAnalyticsService(svc),
			},
			want: &AnalyticsGroupItem{
				AnalyticsService: svc,
				Ids:              []string{"item1"},
				MaxResults:       5,
				OBOCO:            "owner1",
				Output:           "json",
				GroupId:          "grp1",
				ResourceId:       "vid1",
				ResourceKind:     "youtube#video",
			},
		},
		{
			name: "with no options",
			want: &AnalyticsGroupItem{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewAnalyticsGroupItem(tt.opts...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewAnalyticsGroupItem() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnalyticsGroupItem_List(t *testing.T) {
	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("groupId") != "grp1" {
			t.Errorf("groupId = %q, want grp1", r.URL.Query().Get("groupId"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"gi1","groupId":"grp1","resource":{"kind":"youtube#video","id":"vid1"}},{"id":"gi2","groupId":"grp1","resource":{"kind":"youtube#video","id":"vid2"}}]}`))
	}))

	for _, output := range []string{"json", "yaml", "table"} {
		t.Run("list "+output, func(t *testing.T) {
			var buf bytes.Buffer
			err := NewAnalyticsGroupItem(
				WithAnalyticsService(svc),
				WithGroupId("grp1"),
				WithMaxResults(1),
				WithOutput(output),
			).List(&buf)
			if err != nil {
				t.Fatalf("List(%s) error = %v", output, err)
			}
			out := buf.String()
			if !strings.Contains(out, "vid1") || strings.Contains(out, "vid2") {
				t.Errorf("List(%s) output unexpected:\n%s", output, out)
			}
		})
	}
}

func TestAnalyticsGroupItem_Insert(t *testing.T) {
	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var req youtubeanalytics.GroupItem
		if err := json.UnmarshalRead(r.Body, &req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if req.GroupId != "grp1" || req.Resource == nil || req.Resource.Id != "vid1" || req.Resource.Kind != "youtube#video" {
			t.Errorf("unexpected payload: %+v", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"gi-new","groupId":"grp1","resource":{"kind":"youtube#video","id":"vid1"}}`))
	}))

	var buf bytes.Buffer
	err := NewAnalyticsGroupItem(
		WithAnalyticsService(svc),
		WithGroupId("grp1"),
		WithResourceId("vid1"),
		WithResourceKind("youtube#video"),
	).Insert(&buf)
	if err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	if !strings.Contains(buf.String(), "gi-new") {
		t.Errorf("Insert() output = %q, want gi-new", buf.String())
	}
}

func TestAnalyticsGroupItem_Delete(t *testing.T) {
	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Query().Get("id") == "bad" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))

	var buf bytes.Buffer
	err := NewAnalyticsGroupItem(
		WithAnalyticsService(svc),
		WithIds([]string{"ok1", "bad", "ok2"}),
	).Delete(&buf)
	if !errors.Is(err, errDeleteAnalyticsGroupItem) {
		t.Errorf("Delete() error = %v, want %v", err, errDeleteAnalyticsGroupItem)
	}
	out := buf.String()
	if !strings.Contains(out, "ok1") || !strings.Contains(out, "ok2") || strings.Contains(out, "bad") {
		t.Errorf("Delete() output = %q, want ok1 and ok2 without bad", out)
	}
}
