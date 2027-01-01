// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
	"google.golang.org/api/youtubeanalytics/v2"
)

var errWriteFailed = errors.New("write failed")

// ErrWriter is an io.Writer whose Write always fails with Err (or a default error).
type ErrWriter struct {
	Err error
}

func (w ErrWriter) Write([]byte) (int, error) {
	return 0, cmp.Or(w.Err, errWriteFailed)
}

// UseTempRoot opens t.TempDir() as pkg.Root and restores the previous root in t.Cleanup.
func UseTempRoot(t *testing.T) string {
	t.Helper()
	tmpDir := t.TempDir()
	root, err := os.OpenRoot(tmpDir)
	if err != nil {
		t.Fatalf("failed to open temp root: %v", err)
	}
	oldRoot := pkg.Root
	pkg.Root = root
	t.Cleanup(func() {
		pkg.Root = oldRoot
		_ = root.Close()
	})
	return tmpDir
}

// NewTestService creates a youtube.Service backed by the given handler for testing.
// It registers cleanup of the test server automatically.
func NewTestService(t *testing.T, handler http.Handler) *youtube.Service {
	t.Helper()
	ts := httptest.NewTestServer(t, handler)

	svc, err := youtube.NewService(
		t.Context(),
		option.WithEndpoint(ts.URL),
		option.WithHTTPClient(ts.Client()),
		option.WithAPIKey("test-key"),
	)
	if err != nil {
		t.Fatalf("failed to create youtube service: %v", err)
	}
	return svc
}

// NewTestAnalyticsService creates a youtubeanalytics.Service backed by the given
// handler for testing. It registers cleanup of the test server automatically.
func NewTestAnalyticsService(t *testing.T, handler http.Handler) *youtubeanalytics.Service {
	t.Helper()
	ts := httptest.NewTestServer(t, handler)

	svc, err := youtubeanalytics.NewService(
		t.Context(),
		option.WithEndpoint(ts.URL),
		option.WithHTTPClient(ts.Client()),
		option.WithAPIKey("test-key"),
	)
	if err != nil {
		t.Fatalf("failed to create youtube analytics service: %v", err)
	}
	return svc
}

// RunListTest runs the standard json/yaml/table output test matrix.
// mockResponse is the JSON the mock server returns.
// listFn receives a *youtube.Service and output format, returns a function
// that calls List on the resource with a writer.
func RunListTest(
	t *testing.T,
	mockResponse string,
	listFn func(svc *youtube.Service, output string) func(io.Writer) error,
) {
	t.Helper()
	svc := NewTestService(
		t, http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(mockResponse))
			},
		),
	)

	for _, output := range []string{"json", "yaml", "table"} {
		t.Run(
			"list "+output, func(t *testing.T) {
				var buf bytes.Buffer
				if err := listFn(svc, output)(&buf); err != nil {
					t.Errorf("List(%s) error = %v", output, err)
				}
				if buf.Len() == 0 {
					t.Errorf("List(%s) output is empty", output)
				}
			},
		)
	}
}
