// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/jedib0t/go-pretty/v6/table"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"google.golang.org/api/youtube/v3"
	"google.golang.org/api/youtubeanalytics/v2"
)

// testResource is a minimal type that satisfies HasFields for option testing.
type testResource struct {
	Fields
}

type providerContextKey struct{}

// videoExtract is the extract function for Paginate with youtube.VideoListResponse.
func videoExtract(r *youtube.VideoListResponse) ([]*youtube.Video, string) {
	return r.Items, r.NextPageToken
}

func pageJSON(count int, nextToken string) string {
	items := make([]string, count)
	for i := range count {
		items[i] = fmt.Sprintf(`{"id":"v%d"}`, i+1)
	}
	return fmt.Sprintf(`{"items":[%s],"nextPageToken":%q}`, strings.Join(items, ","), nextToken)
}

func TestPaginate(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		maxResults int64
		wantLen    int
		wantErr    bool
	}{
		{
			name: "single page",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, pageJSON(2, ""))
			},
			maxResults: 10,
			wantLen:    2,
		},
		{
			name: "multi page",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Query().Get("pageToken") {
				case "":
					_, _ = io.WriteString(w, pageJSON(20, "page-2"))
				case "page-2":
					_, _ = io.WriteString(w, pageJSON(2, ""))
				}
			},
			maxResults: 22,
			wantLen:    22,
		},
		{
			name: "zero results",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, pageJSON(0, ""))
			},
			maxResults: 10,
			wantLen:    0,
		},
		{
			name: "API error first page",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "internal server error", http.StatusInternalServerError)
			},
			maxResults: 10,
			wantErr:    true,
		},
		{
			name: "API error second page",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("pageToken") == "" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, pageJSON(20, "page-2"))
					return
				}
				http.Error(w, "internal server error", http.StatusInternalServerError)
			},
			maxResults: 40,
			wantLen:    20,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewTestService(t, tt.handler)
			f := &Fields{Service: svc, MaxResults: tt.maxResults}
			got, err := Paginate(f, svc.Videos.List([]string{"id"}), videoExtract, "video list failed")
			if (err != nil) != tt.wantErr {
				t.Errorf("Paginate() error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(got) != tt.wantLen {
				t.Errorf("Paginate() got %d items, want %d", len(got), tt.wantLen)
			}
		})
	}
}

func TestPrintList(t *testing.T) {
	items := []*youtube.Video{
		{Id: "v1", Snippet: &youtube.VideoSnippet{Title: "Title 1"}},
		{Id: "v2", Snippet: &youtube.VideoSnippet{Title: "Title 2"}},
	}
	header := table.Row{"ID", "Title"}
	rowFn := func(v *youtube.Video) table.Row {
		return table.Row{v.Id, v.Snippet.Title}
	}

	tests := []struct {
		name      string
		output    string
		writer    io.Writer
		wantEmpty bool
		wantErr   bool
	}{
		{name: "json output", output: "json"},
		{name: "yaml output", output: "yaml"},
		{name: "table output", output: "table"},
		{name: "unknown output", output: "unknown", wantEmpty: true},
		{name: "table write error", output: "table", writer: ErrWriter{}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := tt.writer
			if w == nil {
				w = &buf
			}
			err := PrintList(tt.output, items, w, header, rowFn)
			if (err != nil) != tt.wantErr {
				t.Fatalf("PrintList(%q) error = %v, wantErr %v", tt.output, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if tt.wantEmpty && buf.Len() != 0 {
				t.Errorf("PrintList(%q) output = %q, want empty", tt.output, buf.String())
			}
			if !tt.wantEmpty && buf.Len() == 0 {
				t.Errorf("PrintList(%q) produced empty output", tt.output)
			}
		})
	}
}

func TestPrintResult(t *testing.T) {
	data := map[string]string{"id": "v1", "title": "Title 1"}

	tests := []struct {
		name      string
		output    string
		writer    io.Writer
		wantEmpty bool
		wantSub   string
		wantErr   bool
	}{
		{name: "json output", output: "json"},
		{name: "yaml output", output: "yaml"},
		{name: "silent output", output: "silent", wantEmpty: true},
		{name: "default output", output: "", wantSub: "Video v1 updated"},
		{name: "default output write error", output: "", writer: ErrWriter{}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := tt.writer
			if w == nil {
				w = &buf
			}
			err := PrintResult(tt.output, data, w, "Video %s updated", "v1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("PrintResult(%q) error = %v, wantErr %v", tt.output, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if tt.wantEmpty && buf.Len() != 0 {
				t.Errorf("PrintResult(%q) should produce no output, got %q", tt.output, buf.String())
			}
			if !tt.wantEmpty && buf.Len() == 0 {
				t.Errorf("PrintResult(%q) produced empty output", tt.output)
			}
			if tt.wantSub != "" && !strings.Contains(buf.String(), tt.wantSub) {
				t.Errorf("PrintResult(%q) = %q, want substring %q", tt.output, buf.String(), tt.wantSub)
			}
		})
	}
}

func TestUseTempRoot(t *testing.T) {
	oldRoot := pkg.Root
	dir := UseTempRoot(t)
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	f, err := pkg.Root.Open("sample.txt")
	if err != nil {
		t.Fatalf("pkg.Root.Open() error = %v", err)
	}
	_ = f.Close()
	if pkg.Root == oldRoot {
		t.Error("UseTempRoot() did not replace pkg.Root")
	}
}

func TestRunListTest(t *testing.T) {
	RunListTest(
		t,
		`{"items":[{"id":"v1","snippet":{"title":"Title 1"}}]}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			return func(w io.Writer) error {
				items, err := Paginate(
					&Fields{Service: svc, MaxResults: 1},
					svc.Videos.List([]string{"id", "snippet"}),
					videoExtract,
					"list failed",
				)
				if err != nil {
					return err
				}
				return PrintList(
					output, items, w, table.Row{"ID", "Title"},
					func(v *youtube.Video) table.Row { return table.Row{v.Id, v.Snippet.Title} },
				)
			}
		},
	)
}

func TestFields_EnsureService(t *testing.T) {
	t.Run("service already set", func(t *testing.T) {
		svc := &youtube.Service{}
		f := &Fields{Service: svc}
		if err := f.EnsureService(); err != nil {
			t.Errorf("EnsureService() error = %v, want nil", err)
		}
		if f.Service != svc {
			t.Error("EnsureService() changed Service pointer")
		}
	})

	t.Run("uses DefaultServiceProvider", func(t *testing.T) {
		originalProvider := DefaultServiceProvider
		t.Cleanup(func() { DefaultServiceProvider = originalProvider })

		wantSvc := &youtube.Service{}
		ctx := context.WithValue(t.Context(), providerContextKey{}, "test-user")
		var called bool
		SetDefaultServiceProvider(func(gotCtx context.Context) (*youtube.Service, error) {
			called = true
			if gotCtx != ctx {
				t.Errorf("ServiceProvider context = %p, want %p", gotCtx, ctx)
			}
			return wantSvc, nil
		})

		f := &Fields{}
		f.SetContext(ctx)
		if err := f.EnsureService(); err != nil {
			t.Fatalf("EnsureService() error = %v, want nil", err)
		}
		if !called || f.Service != wantSvc {
			t.Error("EnsureService() did not invoke provider and assign service")
		}
	})

	t.Run("falls back without context", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CLIENT", "")
		t.Setenv("YUTU_TOKEN", "")
		t.Chdir(t.TempDir())

		f := &Fields{}
		if err := f.EnsureService(); err == nil {
			t.Fatal("expected credential error when no credentials exist, got nil")
		}
	})

	t.Run("uses MCP bearer token from context", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			extra   map[string]any
			wantErr bool
		}{
			{name: "valid access token", extra: map[string]any{"access_token": "tok"}},
			{name: "missing access token", extra: map[string]any{}, wantErr: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mw := sdkauth.RequireBearerToken(func(context.Context, string, *http.Request) (*sdkauth.TokenInfo, error) {
					return &sdkauth.TokenInfo{
						Expiration: time.Now().Add(time.Hour),
						Extra:      tc.extra,
					}, nil
				}, nil)
				var f Fields
				var err error
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Authorization", "Bearer tok")
				mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					f.SetContext(r.Context())
					err = f.EnsureService()
				})).ServeHTTP(httptest.NewRecorder(), req)
				if (err != nil) != tc.wantErr {
					t.Fatalf("EnsureService() error = %v, wantErr %v", err, tc.wantErr)
				}
				if !tc.wantErr && f.Service == nil {
					t.Error("EnsureService() did not initialize Service")
				}
			})
		}
	})
}

func TestSetDefaultServiceProvider_NilRestoresDefault(t *testing.T) {
	originalProvider := DefaultServiceProvider
	t.Cleanup(func() { DefaultServiceProvider = originalProvider })

	SetDefaultServiceProvider(func(context.Context) (*youtube.Service, error) {
		return &youtube.Service{}, nil
	})
	SetDefaultServiceProvider(nil)

	if DefaultServiceProvider == nil {
		t.Fatal("DefaultServiceProvider is nil")
	}
}

func TestWithMaxResults(t *testing.T) {
	tests := []struct {
		name  string
		input int64
		want  int64
	}{
		{name: "positive", input: 42, want: 42},
		{name: "zero becomes MaxInt64", input: 0, want: math.MaxInt64},
		{name: "negative becomes 1", input: -5, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &testResource{}
			WithMaxResults[*testResource](tt.input)(r)
			if r.MaxResults != tt.want {
				t.Errorf("WithMaxResults(%d) = %d, want %d", tt.input, r.MaxResults, tt.want)
			}
		})
	}
}

func TestFields_Options(t *testing.T) {
	ctx := context.WithValue(t.Context(), providerContextKey{}, "value")
	svc := &youtube.Service{}
	analyticsSvc := &youtubeanalytics.Service{}
	ids := []string{"id1", "id2", "id3"}
	parts := []string{"snippet", "contentDetails"}

	r := &testResource{}
	if r.GetFields() != &r.Fields {
		t.Fatal("GetFields() did not return embedded Fields")
	}

	for _, opt := range []func(*testResource){
		WithContext[*testResource](ctx),
		WithIds[*testResource](ids),
		WithParts[*testResource](parts),
		WithOutput[*testResource]("json"),
		WithService[*testResource](svc),
		WithAnalyticsService[*testResource](analyticsSvc),
		WithHl[*testResource]("en"),
		WithChannelId[*testResource]("chan-123"),
		WithOBOCO[*testResource]("owner-456"),
	} {
		opt(r)
	}

	if r.Ctx != ctx || r.Service != svc || r.AnalyticsService != analyticsSvc || r.Output != "json" || r.Hl != "en" || r.ChannelId != "chan-123" || r.OBOCO != "owner-456" {
		t.Errorf("Fields options mismatch: %+v", r.Fields)
	}
	if !slices.Equal(r.Ids, ids) || !slices.Equal(r.Parts, parts) {
		t.Errorf("Fields slices mismatch: ids=%v parts=%v", r.Ids, r.Parts)
	}
}

func TestFields_EnsureAnalyticsService(t *testing.T) {
	t.Run("service already set", func(t *testing.T) {
		svc := &youtubeanalytics.Service{}
		f := &Fields{AnalyticsService: svc}
		if err := f.EnsureAnalyticsService(); err != nil {
			t.Errorf("EnsureAnalyticsService() error = %v, want nil", err)
		}
		if f.AnalyticsService != svc {
			t.Error("EnsureAnalyticsService() changed AnalyticsService pointer")
		}
	})

	t.Run("uses DefaultAnalyticsServiceProvider", func(t *testing.T) {
		originalProvider := DefaultAnalyticsServiceProvider
		t.Cleanup(func() { DefaultAnalyticsServiceProvider = originalProvider })

		wantSvc := &youtubeanalytics.Service{}
		ctx := context.WithValue(t.Context(), providerContextKey{}, "analytics-user")
		var called bool
		SetDefaultAnalyticsServiceProvider(func(gotCtx context.Context) (*youtubeanalytics.Service, error) {
			called = true
			if gotCtx != ctx {
				t.Errorf("AnalyticsServiceProvider context = %p, want %p", gotCtx, ctx)
			}
			return wantSvc, nil
		})

		f := &Fields{}
		f.SetContext(ctx)
		if err := f.EnsureAnalyticsService(); err != nil {
			t.Fatalf("EnsureAnalyticsService() error = %v, want nil", err)
		}
		if !called || f.AnalyticsService != wantSvc {
			t.Error("EnsureAnalyticsService() did not invoke provider and assign service")
		}
	})

	t.Run("falls back without context", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("YUTU_CLIENT", "")
		t.Setenv("YUTU_TOKEN", "")
		t.Chdir(t.TempDir())

		f := &Fields{}
		if err := f.EnsureAnalyticsService(); err == nil {
			t.Fatal("expected credential error when no credentials exist, got nil")
		}
	})

	t.Run("uses MCP bearer token from context", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			extra   map[string]any
			wantErr bool
		}{
			{name: "valid access token", extra: map[string]any{"access_token": "tok"}},
			{name: "missing access token", extra: map[string]any{}, wantErr: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mw := sdkauth.RequireBearerToken(func(context.Context, string, *http.Request) (*sdkauth.TokenInfo, error) {
					return &sdkauth.TokenInfo{
						Expiration: time.Now().Add(time.Hour),
						Extra:      tc.extra,
					}, nil
				}, nil)
				var f Fields
				var err error
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Authorization", "Bearer tok")
				mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					f.SetContext(r.Context())
					err = f.EnsureAnalyticsService()
				})).ServeHTTP(httptest.NewRecorder(), req)
				if (err != nil) != tc.wantErr {
					t.Fatalf("EnsureAnalyticsService() error = %v, wantErr %v", err, tc.wantErr)
				}
				if !tc.wantErr && f.AnalyticsService == nil {
					t.Error("EnsureAnalyticsService() did not initialize AnalyticsService")
				}
			})
		}
	})
}

func TestSetDefaultAnalyticsServiceProvider_NilRestoresDefault(t *testing.T) {
	originalProvider := DefaultAnalyticsServiceProvider
	t.Cleanup(func() { DefaultAnalyticsServiceProvider = originalProvider })

	SetDefaultAnalyticsServiceProvider(func(context.Context) (*youtubeanalytics.Service, error) {
		return &youtubeanalytics.Service{}, nil
	})
	SetDefaultAnalyticsServiceProvider(nil)

	if DefaultAnalyticsServiceProvider == nil {
		t.Fatal("DefaultAnalyticsServiceProvider is nil")
	}
}
