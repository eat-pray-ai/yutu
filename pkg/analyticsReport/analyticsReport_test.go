// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsReport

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

func TestNewAnalyticsReport(t *testing.T) {
	svc := &youtubeanalytics.Service{}

	tests := []struct {
		name string
		opts []Option
		want IAnalyticsReport
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds("channel==MINE"),
				WithStartDate("2026-01-01"),
				WithEndDate("2026-01-31"),
				WithMetrics([]string{"views", "estimatedMinutesWatched"}),
				WithDimensions([]string{"day", "video"}),
				WithFilters("country==US"),
				WithSort([]string{"-views"}),
				WithCurrency("USD"),
				WithMaxResults(10),
				WithStartIndex(2),
				WithIncludeHistoricalChannelData(new(true)),
				WithOutput("json"),
				WithAnalyticsService(svc),
			},
			want: &AnalyticsReport{
				AnalyticsService:             svc,
				MaxResults:                   10,
				Output:                       "json",
				Ids:                          "channel==MINE",
				StartDate:                    "2026-01-01",
				EndDate:                      "2026-01-31",
				Metrics:                      []string{"views", "estimatedMinutesWatched"},
				Dimensions:                   []string{"day", "video"},
				Filters:                      "country==US",
				Sort:                         []string{"-views"},
				Currency:                     "USD",
				StartIndex:                   2,
				IncludeHistoricalChannelData: new(true),
			},
		},
		{
			name: "with no options",
			want: &AnalyticsReport{},
		},
		{
			name: "nil boolean option does not overwrite",
			opts: []Option{
				WithIncludeHistoricalChannelData(new(false)),
				WithIncludeHistoricalChannelData(nil),
			},
			want: &AnalyticsReport{
				IncludeHistoricalChannelData: new(false),
			},
		},
		{
			name: "non-positive maxResults and startIndex ignored",
			opts: []Option{
				WithMaxResults(-5),
				WithStartIndex(0),
			},
			want: &AnalyticsReport{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewAnalyticsReport(tt.opts...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewAnalyticsReport() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnalyticsReport_JSONUnmarshal(t *testing.T) {
	raw := `{"ids":"channel==MINE","start_date":"2026-01-01","end_date":"2026-01-31","metrics":["views"],"dimensions":["video"],"sort":["-views"],"max_results":5,"output":"json"}`
	var got AnalyticsReport
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if got.Ids != "channel==MINE" {
		t.Errorf("Ids = %q, want %q", got.Ids, "channel==MINE")
	}
	if got.StartDate != "2026-01-01" || got.EndDate != "2026-01-31" {
		t.Errorf("dates = %q..%q", got.StartDate, got.EndDate)
	}
	if got.MaxResults != 5 || got.Output != "json" {
		t.Errorf("MaxResults=%d Output=%q", got.MaxResults, got.Output)
	}
}

func TestAnalyticsReport_Get(t *testing.T) {
	const mockBody = `{
		"kind": "youtubeAnalytics#resultTable",
		"columnHeaders": [
			{"name": "video", "columnType": "DIMENSION", "dataType": "STRING"},
			{"name": "views", "columnType": "METRIC", "dataType": "INTEGER"},
			{"name": "averageViewPercentage", "columnType": "METRIC", "dataType": "FLOAT"}
		],
		"rows": [["vid1", 1234, 45.67]]
	}`

	tests := []struct {
		name    string
		opts    []Option
		status  int
		body    string
		verify  func(*testing.T, *http.Request)
		wantErr bool
	}{
		{
			name: "all query parameters forwarded",
			opts: []Option{
				WithIds("channel==MINE"),
				WithStartDate("2026-12-01"),
				WithEndDate("2026-12-31"),
				WithMetrics([]string{"views", "averageViewPercentage"}),
				WithDimensions([]string{"video"}),
				WithFilters("country==US"),
				WithSort([]string{"-views"}),
				WithCurrency("USD"),
				WithMaxResults(5),
				WithStartIndex(1),
				WithIncludeHistoricalChannelData(new(true)),
			},
			status: http.StatusOK,
			body:   mockBody,
			verify: func(t *testing.T, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}
				q := r.URL.Query()
				checks := map[string]string{
					"ids":                          "channel==MINE",
					"startDate":                    "2026-12-01",
					"endDate":                      "2026-12-31",
					"metrics":                      "views,averageViewPercentage",
					"dimensions":                   "video",
					"filters":                      "country==US",
					"sort":                         "-views",
					"currency":                     "USD",
					"maxResults":                   "5",
					"startIndex":                   "1",
					"includeHistoricalChannelData": "true",
				}
				for k, want := range checks {
					if got := q.Get(k); got != want {
						t.Errorf("query %s = %q, want %q", k, got, want)
					}
				}
			},
		},
		{
			name: "minimal query parameters omit optional params",
			opts: []Option{
				WithIds("channel==MINE"),
				WithStartDate("2026-12-01"),
				WithEndDate("2026-12-31"),
				WithMetrics([]string{"views"}),
			},
			status: http.StatusOK,
			body:   mockBody,
			verify: func(t *testing.T, r *http.Request) {
				q := r.URL.Query()
				for _, omitted := range []string{"dimensions", "filters", "sort", "currency", "maxResults", "startIndex", "includeHistoricalChannelData"} {
					if q.Has(omitted) {
						t.Errorf("expected query %s to be omitted, got %q", omitted, q.Get(omitted))
					}
				}
			},
		},
		{
			name: "api error returned",
			opts: []Option{
				WithIds("channel==MINE"),
				WithStartDate("2026-12-01"),
				WithEndDate("2026-12-31"),
				WithMetrics([]string{"views"}),
			},
			status:  http.StatusForbidden,
			body:    `{"error":{"code":403,"message":"Forbidden"}}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.verify != nil {
					tt.verify(t, r)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))

			opts := append([]Option{WithAnalyticsService(svc)}, tt.opts...)
			got, err := NewAnalyticsReport(opts...).Get()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Get() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && len(got.Rows) != 1 {
				t.Errorf("len(Rows) = %d, want 1", len(got.Rows))
			}
		})
	}
}

func TestAnalyticsReport_Query(t *testing.T) {
	const mockBody = `{
		"kind": "youtubeAnalytics#resultTable",
		"columnHeaders": [
			{"name": "video", "columnType": "DIMENSION", "dataType": "STRING"},
			{"name": "views", "columnType": "METRIC", "dataType": "INTEGER"},
			{"name": "averageViewPercentage", "columnType": "METRIC", "dataType": "FLOAT"}
		],
		"rows": [["vid1", 27468, 43.15]]
	}`

	svc := common.NewTestAnalyticsService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(mockBody))
	}))

	for _, output := range []string{"json", "yaml", "table"} {
		t.Run("output "+output, func(t *testing.T) {
			var buf bytes.Buffer
			r := NewAnalyticsReport(
				WithAnalyticsService(svc),
				WithIds("channel==MINE"),
				WithStartDate("2026-12-01"),
				WithEndDate("2026-12-31"),
				WithMetrics([]string{"views", "averageViewPercentage"}),
				WithDimensions([]string{"video"}),
				WithOutput(output),
			)
			if err := r.Query(&buf); err != nil {
				t.Fatalf("Query(%s) error = %v", output, err)
			}
			out := buf.String()
			if !strings.Contains(out, "vid1") || !strings.Contains(out, "27468") || !strings.Contains(out, "43.15") {
				t.Errorf("Query(%s) output missing expected values:\n%s", output, out)
			}
		})
	}

	t.Run("writer error propagated", func(t *testing.T) {
		wantErr := errors.New("boom")
		r := NewAnalyticsReport(
			WithAnalyticsService(svc),
			WithIds("channel==MINE"),
			WithStartDate("2026-12-01"),
			WithEndDate("2026-12-31"),
			WithMetrics([]string{"views"}),
			WithOutput("table"),
		)
		if err := r.Query(common.ErrWriter{Err: wantErr}); !errors.Is(err, wantErr) {
			t.Errorf("Query() error = %v, want %v", err, wantErr)
		}
	})
}
