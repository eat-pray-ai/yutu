// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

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

func TestNewAnalyticsGroup(t *testing.T) {
	svc := &youtubeanalytics.Service{}

	tests := []struct {
		name string
		opts []Option
		want IAnalyticsGroup
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"grp1", "grp2"}),
				WithMine(new(true)),
				WithTitle("Series A"),
				WithItemType("youtube#video"),
				WithMaxResults(10),
				WithOBOCO("owner123"),
				WithOutput("json"),
				WithAnalyticsService(svc),
			},
			want: &AnalyticsGroup{
				AnalyticsService: svc,
				Ids:              []string{"grp1", "grp2"},
				MaxResults:       10,
				OBOCO:            "owner123",
				Output:           "json",
				Mine:             new(true),
				Title:            "Series A",
				ItemType:         "youtube#video",
			},
		},
		{
			name: "with no options",
			want: &AnalyticsGroup{},
		},
		{
			name: "nil boolean option does not overwrite",
			opts: []Option{
				WithMine(new(false)),
				WithMine(nil),
			},
			want: &AnalyticsGroup{
				Mine: new(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewAnalyticsGroup(tt.opts...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewAnalyticsGroup() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnalyticsGroup_Get(t *testing.T) {
	t.Run("paginates and respects query parameters", func(t *testing.T) {
		svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if q.Get("mine") != "true" {
				t.Errorf("mine = %q, want true", q.Get("mine"))
			}
			if q.Get("onBehalfOfContentOwner") != "owner1" {
				t.Errorf("onBehalfOfContentOwner = %q, want owner1", q.Get("onBehalfOfContentOwner"))
			}
			w.Header().Set("Content-Type", "application/json")
			if q.Get("pageToken") == "" {
				_, _ = w.Write([]byte(`{"items":[{"id":"g1","snippet":{"title":"First"}}],"nextPageToken":"p2"}`))
				return
			}
			if q.Get("pageToken") != "p2" {
				t.Errorf("pageToken = %q, want p2", q.Get("pageToken"))
			}
			_, _ = w.Write([]byte(`{"items":[{"id":"g2","snippet":{"title":"Second"}}]}`))
		}))

		got, err := NewAnalyticsGroup(
			WithAnalyticsService(svc),
			WithMine(new(true)),
			WithOBOCO("owner1"),
		).Get()
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if len(got) != 2 || got[0].Id != "g1" || got[1].Id != "g2" {
			t.Errorf("Get() = %+v, want 2 groups", got)
		}
	})

	t.Run("caps results at maxResults", func(t *testing.T) {
		svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("id") != "g1,g2" {
				t.Errorf("id = %q, want g1,g2", r.URL.Query().Get("id"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"id":"g1"},{"id":"g2"}],"nextPageToken":"p2"}`))
		}))

		got, err := NewAnalyticsGroup(
			WithAnalyticsService(svc),
			WithIds([]string{"g1", "g2"}),
			WithMaxResults(1),
		).Get()
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if len(got) != 1 || got[0].Id != "g1" {
			t.Errorf("len(got) = %d, want 1", len(got))
		}
	})

	t.Run("api error returned", func(t *testing.T) {
		svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		_, err := NewAnalyticsGroup(WithAnalyticsService(svc), WithMine(new(true))).Get()
		if !errors.Is(err, errGetAnalyticsGroup) {
			t.Errorf("Get() error = %v, want %v", err, errGetAnalyticsGroup)
		}
	})
}

func TestAnalyticsGroup_List(t *testing.T) {
	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"g1","snippet":{"title":"Tutorials","publishedAt":"2026-01-01T00:00:00Z"},"contentDetails":{"itemType":"youtube#video","itemCount":"3"}}]}`))
	}))

	for _, output := range []string{"json", "yaml", "table"} {
		t.Run("list "+output, func(t *testing.T) {
			var buf bytes.Buffer
			err := NewAnalyticsGroup(
				WithAnalyticsService(svc),
				WithMine(new(true)),
				WithOutput(output),
			).List(&buf)
			if err != nil {
				t.Fatalf("List(%s) error = %v", output, err)
			}
			if !strings.Contains(buf.String(), "Tutorials") {
				t.Errorf("List(%s) output missing title:\n%s", output, buf.String())
			}
		})
	}
}

func TestAnalyticsGroup_Insert(t *testing.T) {
	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var req youtubeanalytics.Group
		if err := json.UnmarshalRead(r.Body, &req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if req.Snippet == nil || req.Snippet.Title != "Series A" {
			t.Errorf("snippet.title = %+v, want Series A", req.Snippet)
		}
		if req.ContentDetails == nil || req.ContentDetails.ItemType != "youtube#video" {
			t.Errorf("contentDetails.itemType = %+v, want youtube#video", req.ContentDetails)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"grp-new","snippet":{"title":"Series A"},"contentDetails":{"itemType":"youtube#video"}}`))
	}))

	var buf bytes.Buffer
	err := NewAnalyticsGroup(
		WithAnalyticsService(svc),
		WithTitle("Series A"),
		WithItemType("youtube#video"),
	).Insert(&buf)
	if err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	if !strings.Contains(buf.String(), "grp-new") {
		t.Errorf("Insert() output = %q, want grp-new", buf.String())
	}
}

func TestAnalyticsGroup_Update(t *testing.T) {
	t.Run("missing id returns error", func(t *testing.T) {
		var buf bytes.Buffer
		err := NewAnalyticsGroup(WithTitle("Renamed")).Update(&buf)
		if !errors.Is(err, errMissingGroupId) {
			t.Errorf("Update() error = %v, want %v", err, errMissingGroupId)
		}
	})

	t.Run("updates group title", func(t *testing.T) {
		svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut {
				t.Errorf("method = %s, want PUT", r.Method)
			}
			var req youtubeanalytics.Group
			if err := json.UnmarshalRead(r.Body, &req); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if req.Id != "grp-1" || req.Snippet == nil || req.Snippet.Title != "Renamed" {
				t.Errorf("unexpected update payload: %+v", req)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"grp-1","snippet":{"title":"Renamed"}}`))
		}))

		var buf bytes.Buffer
		err := NewAnalyticsGroup(
			WithAnalyticsService(svc),
			WithIds([]string{"grp-1"}),
			WithTitle("Renamed"),
		).Update(&buf)
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if !strings.Contains(buf.String(), "grp-1") {
			t.Errorf("Update() output = %q, want grp-1", buf.String())
		}
	})
}

func TestAnalyticsGroup_Delete(t *testing.T) {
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
	err := NewAnalyticsGroup(
		WithAnalyticsService(svc),
		WithIds([]string{"ok1", "bad", "ok2"}),
	).Delete(&buf)
	if !errors.Is(err, errDeleteAnalyticsGroup) {
		t.Errorf("Delete() error = %v, want %v", err, errDeleteAnalyticsGroup)
	}
	out := buf.String()
	if !strings.Contains(out, "ok1") || !strings.Contains(out, "ok2") || strings.Contains(out, "bad") {
		t.Errorf("Delete() output = %q, want ok1 and ok2 without bad", out)
	}
}
