// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package video

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewVideo(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want IVideo[youtube.Video]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithIds([]string{"video1", "video2"}),
				WithAutoLevels(new(true)),
				WithFile("/path/to/video.mp4"),
				WithTitle("Test Video"),
				WithDescription(new("Test description")),
				WithTags([]string{"tag1", "tag2"}),
				WithLanguage(new("en")),
				WithLocale("en_US"),
				WithLicense("youtube"),
				WithThumbnail("/path/to/thumb.jpg"),
				WithRating("like"),
				WithChart("mostPopular"),
				WithComments("abuse comment"),
				WithPlaylistId("playlist123"),
				WithCategory("22"),
				WithPrivacy("public"),
				WithForKids(new(true)),
				WithEmbeddable(new(true)),
				WithPublishAt(new("2026-08-18T15:00:00Z")),
				WithRegionCode("US"),
				WithReasonId("reason1"),
				WithSecondaryReasonId("reason2"),
				WithStabilize(new(true)),
				WithMaxHeight(1080),
				WithMaxWidth(1920),
				WithRecordingDate(new("2026-01-01T00:00:00Z")),
				WithContainsSyntheticMedia(new(true)),
				WithNotifySubscribers(new(true)),
				WithPublicStatsViewable(new(true)),
				WithHl("en"),
				WithChannelId("channel123"),
				WithMaxResults(50),
				WithOBOCO("owner123"),
				WithOBOCOC("ownerChannel123"),
				WithParts([]string{"id", "snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Video{
				Service:                svc,
				Parts:                  []string{"id", "snippet"},
				Output:                 "json",
				Ids:                    []string{"video1", "video2"},
				MaxResults:             50,
				Hl:                     "en",
				ChannelId:              "channel123",
				OBOCO:                  "owner123",
				AutoLevels:             new(true),
				File:                   "/path/to/video.mp4",
				Title:                  "Test Video",
				Description:            new("Test description"),
				Tags:                   []string{"tag1", "tag2"},
				Language:               new("en"),
				Locale:                 "en_US",
				License:                "youtube",
				Thumbnail:              "/path/to/thumb.jpg",
				Rating:                 "like",
				Chart:                  "mostPopular",
				Comments:               "abuse comment",
				PlaylistId:             "playlist123",
				CategoryId:             "22",
				Privacy:                "public",
				ForKids:                new(true),
				Embeddable:             new(true),
				PublishAt:              new("2026-08-18T15:00:00Z"),
				RegionCode:             "US",
				ReasonId:               "reason1",
				SecondaryReasonId:      "reason2",
				Stabilize:              new(true),
				MaxHeight:              1080,
				MaxWidth:               1920,
				RecordingDate:          new("2026-01-01T00:00:00Z"),
				ContainsSyntheticMedia: new(true),
				NotifySubscribers:      new(true),
				PublicStatsViewable:    new(true),
				OBOCOC:                 "ownerChannel123",
			},
		},
		{
			name: "with no options",
			want: &Video{},
		},
		{
			name: "nil boolean options do not overwrite",
			opts: []Option{
				WithAutoLevels(new(false)),
				WithForKids(new(false)),
				WithEmbeddable(new(false)),
				WithStabilize(new(false)),
				WithContainsSyntheticMedia(new(false)),
				WithNotifySubscribers(new(false)),
				WithPublicStatsViewable(new(false)),
				WithAutoLevels(nil),
				WithForKids(nil),
				WithEmbeddable(nil),
				WithStabilize(nil),
				WithContainsSyntheticMedia(nil),
				WithNotifySubscribers(nil),
				WithPublicStatsViewable(nil),
			},
			want: &Video{
				AutoLevels:             new(false),
				ForKids:                new(false),
				Embeddable:             new(false),
				Stabilize:              new(false),
				ContainsSyntheticMedia: new(false),
				NotifySubscribers:      new(false),
				PublicStatsViewable:    new(false),
			},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewVideo(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewVideo() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestVideo_Update_ClearableMetadata(t *testing.T) {
	for _, tt := range []struct {
		name              string
		input             string
		privacy           string
		wantDescription   string
		wantLanguage      string
		wantPublishAt     string
		wantRecordingDate string
		recordingPart     bool
	}{
		{name: "omitted preserves", input: `{}`, privacy: "private", wantDescription: "Original", wantLanguage: "en", wantPublishAt: "2027-01-01T00:00:00Z"},
		{name: "empty clears", input: `{"description":"","language":"","publish_at":"","recording_date":""}`, privacy: "private", recordingPart: true},
		{name: "clear does not require private", input: `{"publish_at":""}`, privacy: "public", wantDescription: "Original", wantLanguage: "en"},
		{name: "nonempty replaces", input: `{"description":"New","language":"ja","publish_at":"2028-01-01T00:00:00Z","recording_date":"2020-01-01T00:00:00Z"}`, privacy: "private", wantDescription: "New", wantLanguage: "ja", wantPublishAt: "2028-01-01T00:00:00Z", wantRecordingDate: "2020-01-01T00:00:00Z", recordingPart: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var body map[string]map[string]any
			var parts string
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"video-id","snippet":{"title":"Title","categoryId":"22","description":"Original","defaultLanguage":"en"},"status":{"privacyStatus":"`+tt.privacy+`","publishAt":"2027-01-01T00:00:00Z"}}]}`)
					return
				}
				parts = r.URL.Query().Get("part")
				var raw struct {
					Snippet          map[string]any `json:"snippet"`
					Status           map[string]any `json:"status"`
					RecordingDetails map[string]any `json:"recordingDetails"`
				}
				if err := json.UnmarshalRead(r.Body, &raw); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				body = map[string]map[string]any{"snippet": raw.Snippet, "status": raw.Status, "recordingDetails": raw.RecordingDetails}
				_, _ = io.WriteString(w, `{"id":"video-id"}`)
			}))
			var input Video
			if err := json.Unmarshal([]byte(tt.input), &input); err != nil {
				t.Fatal(err)
			}
			input.Service, input.Ids, input.MaxResults, input.Output = svc, []string{"video-id"}, 1, "silent"
			if err := input.Update(io.Discard); err != nil {
				t.Fatal(err)
			}
			if body == nil {
				t.Fatal("missing update request")
			}
			for _, field := range []struct{ part, key, want string }{
				{"snippet", "description", tt.wantDescription},
				{"snippet", "defaultLanguage", tt.wantLanguage},
				{"status", "publishAt", tt.wantPublishAt},
				{"recordingDetails", "recordingDate", tt.wantRecordingDate},
			} {
				got, present := body[field.part][field.key]
				if field.want == "" {
					if present {
						t.Errorf("%s.%s should be omitted for clearing, got %v", field.part, field.key, got)
					}
				} else if got != field.want {
					t.Errorf("%s.%s = %v, want %q", field.part, field.key, got, field.want)
				}
			}
			if strings.Contains(parts, "recordingDetails") != tt.recordingPart {
				t.Errorf("unexpected update parts: %s", parts)
			}
			if tt.recordingPart && body["recordingDetails"] == nil {
				t.Error("recordingDetails object missing")
			}
		})
	}
}

func TestVideo_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "by id with hl, locale, and categoryId",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithHl("en"),
				WithLocale("en_US"),
				WithCategory("10"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				for k, want := range map[string]string{
					"id":              "video-id",
					"hl":              "en",
					"locale":          "en_US",
					"videoCategoryId": "10",
				} {
					if got := q.Get(k); got != want {
						t.Errorf("expected %s=%s, got %s", k, want, got)
					}
				}
			},
			wantLen: 1,
		},
		{
			name: "by myRating",
			opts: []Option{WithRating("like"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("myRating") != "like" {
					t.Errorf("expected myRating=like, got %s", r.URL.Query().Get("myRating"))
				}
			},
			wantLen: 1,
		},
		{
			name: "by chart with regionCode, dimensions, and content owner",
			opts: []Option{
				WithChart("mostPopular"),
				WithRegionCode("US"),
				WithMaxHeight(1080),
				WithMaxWidth(1920),
				WithOBOCO("owner-id"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				for k, want := range map[string]string{
					"chart":                  "mostPopular",
					"regionCode":             "US",
					"maxHeight":              "1080",
					"maxWidth":               "1920",
					"onBehalfOfContentOwner": "owner-id",
				} {
					if got := q.Get(k); got != want {
						t.Errorf("expected %s=%s, got %s", k, want, got)
					}
				}
			},
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				svc := common.NewTestService(
					t, http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							if tt.verify != nil {
								tt.verify(r)
							}
							w.Header().Set("Content-Type", "application/json")
							_, _ = io.WriteString(
								w, `{"items":[{"id":"video-1","snippet":{"title":"Video 1"}}]}`,
							)
						},
					),
				)

				v := NewVideo(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := v.Get()
				if err != nil {
					t.Fatalf("Video.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Video.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestVideo_List(t *testing.T) {
	mockResponse := `{
		"items": [
			{"id": "video-1", "snippet": {"channelId": "channel-1", "title": "Video 1"}, "statistics": {"viewCount": "100"}},
			{"id": "video-2"},
			{"id": "video-3", "snippet": {"title": "Video 3", "channelId": "ch-3"}},
			{"id": "video-4", "statistics": {"viewCount": "500"}}
		]
	}`

	common.RunListTest(
		t, mockResponse,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			v := NewVideo(
				WithService(svc),
				WithOutput(output),
				WithIds([]string{"video-1"}),
				WithMaxResults(5),
			)
			return v.List
		},
	)
}

func decodeMultipartJSON(t *testing.T, r *http.Request, dst any) {
	t.Helper()
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil {
		t.Fatalf("failed to parse Content-Type %q: %v", ct, err)
	}
	if !strings.HasPrefix(mediaType, "multipart/") {
		t.Fatalf("expected multipart content type, got %s", mediaType)
	}
	boundary := params["boundary"]
	if boundary == "" {
		t.Fatalf("missing multipart boundary in Content-Type %q", ct)
	}
	part, err := multipart.NewReader(r.Body, boundary).NextPart()
	if err != nil {
		t.Fatalf("failed to read first multipart part: %v", err)
	}
	defer func() { _ = part.Close() }()
	if err := json.UnmarshalRead(part, dst); err != nil {
		t.Fatalf("failed to decode multipart JSON: %v", err)
	}
}

func TestVideo_Insert(t *testing.T) {
	tmpDir := common.UseTempRoot(t)
	if err := os.WriteFile(
		filepath.Join(tmpDir, "test_video.mp4"), []byte("dummy video content"), 0o644,
	); err != nil {
		t.Fatalf("failed to create dummy file: %v", err)
	}

	tests := []struct {
		name      string
		opts      []Option
		handler   http.HandlerFunc
		verify    func(*http.Request)
		wantErr   bool
		targetErr error
	}{
		{
			name: "insert explicit false status fields",
			opts: []Option{
				WithFile("test_video.mp4"),
				WithEmbeddable(new(false)),
				WithPublicStatsViewable(new(false)),
			},
			verify: func(r *http.Request) {
				var body struct {
					Status map[string]any `json:"status"`
				}
				decodeMultipartJSON(t, r, &body)
				for _, field := range []string{"embeddable", "publicStatsViewable"} {
					if value, present := body.Status[field]; !present || value != false {
						t.Errorf("status.%s must be present and false, got %v (present=%v)", field, value, present)
					}
				}
			},
		},
		{
			name: "insert video with options and default yutu tag",
			opts: []Option{
				WithFile("test_video.mp4"),
				WithTitle("New Video"),
				WithPrivacy("public"),
				WithAutoLevels(new(true)),
				WithNotifySubscribers(new(true)),
				WithStabilize(new(true)),
				WithOBOCO("owner-id"),
				WithOBOCOC("channel-id"),
			},
			verify: func(r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				q := r.URL.Query()
				for k, want := range map[string]string{
					"autoLevels":                    "true",
					"notifySubscribers":             "true",
					"stabilize":                     "true",
					"onBehalfOfContentOwner":        "owner-id",
					"onBehalfOfContentOwnerChannel": "channel-id",
				} {
					if got := q.Get(k); got != want {
						t.Errorf("expected %s=%s, got %s", k, want, got)
					}
				}
				var body youtube.Video
				decodeMultipartJSON(t, r, &body)
				if body.Snippet == nil || body.Snippet.Title != "New Video" {
					t.Errorf("expected snippet.title=New Video, got %+v", body.Snippet)
				}
				if !slices.Equal(body.Snippet.Tags, []string{"yutu🐰"}) {
					t.Errorf("expected [yutu🐰] tag, got %v", body.Snippet.Tags)
				}
				if body.Status == nil || body.Status.PrivacyStatus != "public" {
					t.Errorf("expected status.privacyStatus=public, got %+v", body.Status)
				}
			},
		},
		{
			name: "insert video with recording date and boolean options",
			opts: []Option{
				WithFile("test_video.mp4"),
				WithTitle("Dated Video"),
				WithPrivacy("private"),
				WithRecordingDate(new("2024-06-15T10:00:00Z")),
				WithForKids(new(true)),
				WithEmbeddable(new(true)),
				WithContainsSyntheticMedia(new(true)),
				WithPublicStatsViewable(new(true)),
			},
			verify: func(r *http.Request) {
				if !strings.Contains(r.URL.Query().Get("part"), "recordingDetails") {
					t.Errorf("expected part to contain recordingDetails, got %s", r.URL.Query().Get("part"))
				}
				var body youtube.Video
				decodeMultipartJSON(t, r, &body)
				if body.RecordingDetails == nil || body.RecordingDetails.RecordingDate != "2024-06-15T10:00:00Z" {
					t.Errorf("expected recordingDate=2024-06-15T10:00:00Z, got %+v", body.RecordingDetails)
				}
				if body.Status == nil || !body.Status.SelfDeclaredMadeForKids || !body.Status.Embeddable || !body.Status.ContainsSyntheticMedia || !body.Status.PublicStatsViewable {
					t.Errorf("expected all boolean status fields true, got %+v", body.Status)
				}
			},
		},
		{
			name: "empty title uses filename",
			opts: []Option{WithFile("test_video.mp4"), WithPrivacy("public")},
			verify: func(r *http.Request) {
				var body youtube.Video
				decodeMultipartJSON(t, r, &body)
				if body.Snippet == nil || body.Snippet.Title != "test_video" {
					t.Errorf("expected snippet.title=test_video, got %+v", body.Snippet)
				}
			},
		},
		{
			name: "existing yutu tag is not duplicated",
			opts: []Option{
				WithFile("test_video.mp4"),
				WithTitle("Tagged Video"),
				WithTags([]string{"yutu🐰", "existing"}),
				WithPrivacy("public"),
			},
			verify: func(r *http.Request) {
				var body youtube.Video
				decodeMultipartJSON(t, r, &body)
				if !slices.Equal(body.Snippet.Tags, []string{"yutu🐰", "existing"}) {
					t.Errorf("expected [yutu🐰 existing], got %v", body.Snippet.Tags)
				}
			},
		},
		{
			name: "explicit empty tags does not add yutu",
			opts: []Option{
				WithFile("test_video.mp4"),
				WithTitle("Empty Tagged Video"),
				WithTags([]string{}),
				WithPrivacy("public"),
			},
			verify: func(r *http.Request) {
				var body youtube.Video
				decodeMultipartJSON(t, r, &body)
				if len(body.Snippet.Tags) != 0 {
					t.Errorf("expected no tags, got %v", body.Snippet.Tags)
				}
			},
		},
		{
			name:    "non-existent file error",
			opts:    []Option{WithFile("non_existent.mp4")},
			wantErr: true,
		},
		{
			name: "playlist item error",
			opts: []Option{WithFile("test_video.mp4"), WithPlaylistId("playlist-id")},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/playlistItems") {
					http.Error(w, "playlist failure", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"new-video-id","snippet":{"title":"New Video","description":"Description","channelId":"channel-id"},"status":{"privacyStatus":"public"}}`)
			},
			wantErr:   true,
			targetErr: errInsertPlaylistItem,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := tt.handler
			if handler == nil {
				handler = func(w http.ResponseWriter, r *http.Request) {
					if tt.verify != nil {
						tt.verify(r)
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"id":"new-video-id","snippet":{"title":"New Video"},"status":{"privacyStatus":"public"}}`)
				}
			}
			svc := common.NewTestService(t, handler)
			v := NewVideo(append([]Option{WithService(svc)}, tt.opts...)...)
			err := v.Insert(&bytes.Buffer{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("Video.Insert() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.targetErr != nil && !errors.Is(err, tt.targetErr) {
				t.Errorf("Video.Insert() error = %v, want %v", err, tt.targetErr)
			}
		})
	}

	t.Run("does not return early after upload on thumbnail error", func(t *testing.T) {
		var sawPlaylistInsert bool
		svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(r.URL.Path, "/playlistItems") {
				sawPlaylistInsert = true
				_, _ = io.WriteString(w, `{"id":"playlist-item-id"}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"new-video-id","snippet":{"title":"New Video","description":"Description","channelId":"channel-id"},"status":{"privacyStatus":"public"}}`)
		}))

		v := NewVideo(
			WithService(svc),
			WithFile("test_video.mp4"),
			WithThumbnail("missing.jpg"),
			WithPlaylistId("playlist-id"),
		)
		var buf bytes.Buffer
		err := v.Insert(&buf)
		if !errors.Is(err, errSetThumbnail) {
			t.Errorf("Video.Insert() error = %v, want errSetThumbnail", err)
		}
		if !sawPlaylistInsert {
			t.Error("Video.Insert() returned before inserting playlist item")
		}
		if !strings.Contains(buf.String(), "Video inserted: new-video-id") {
			t.Errorf("Video.Insert() output = %q, want final insert output", buf.String())
		}
	})
}

func TestVideo_Update(t *testing.T) {
	common.UseTempRoot(t)

	tests := []struct {
		name        string
		opts        []Option
		getResponse string
		verify      func(*http.Request)
		wantErr     bool
	}{
		{
			name: "update title, description, and content owner",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithTitle("Updated Title"),
				WithDescription(new("Updated Description")),
				WithOBOCO("owner-id"),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"}}]}`,
			verify: func(r *http.Request) {
				if r.Method != http.MethodPut {
					return
				}
				q := r.URL.Query()
				if q.Get("part") != "snippet,status" {
					t.Errorf("expected part=snippet,status, got %s", q.Get("part"))
				}
				if q.Get("onBehalfOfContentOwner") != "owner-id" {
					t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
				}
				var body youtube.Video
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Id != "video-id" || body.Snippet == nil || body.Snippet.Title != "Updated Title" || body.Snippet.Description != "Updated Description" {
					t.Errorf("unexpected update body: %+v", body)
				}
			},
		},
		{
			name: "update tags, language, license, categoryId, privacy",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithTags([]string{"new-tag"}),
				WithLanguage(new("ja")),
				WithLicense("creativeCommon"),
				WithCategory("22"),
				WithPrivacy("unlisted"),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public","license":"youtube","embeddable":true,"publicStatsViewable":true}}]}`,
			verify: func(r *http.Request) {
				if r.Method != http.MethodPut {
					return
				}
				var body youtube.Video
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Snippet.DefaultLanguage != "ja" || body.Status.License != "creativeCommon" || body.Snippet.CategoryId != "22" || body.Status.PrivacyStatus != "unlisted" {
					t.Errorf("unexpected updated fields: %+v %+v", body.Snippet, body.Status)
				}
				if !slices.Contains(body.Snippet.Tags, "new-tag") {
					t.Errorf("expected new-tag in %v", body.Snippet.Tags)
				}
			},
		},
		{
			name: "publishAt on private video",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithPublishAt(new("2026-08-18T15:00:00Z")),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"private"}}]}`,
			verify: func(r *http.Request) {
				if r.Method != http.MethodPut {
					return
				}
				var body youtube.Video
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Status.PublishAt != "2026-08-18T15:00:00Z" || body.Status.PrivacyStatus != "private" {
					t.Errorf("unexpected scheduled status: %+v", body.Status)
				}
			},
		},
		{
			name: "publishAt with explicit private on public video",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithPrivacy("private"),
				WithPublishAt(new("2026-08-18T15:00:00Z")),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public"}}]}`,
			verify: func(r *http.Request) {
				if r.Method != http.MethodPut {
					return
				}
				var body youtube.Video
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if body.Status.PublishAt != "2026-08-18T15:00:00Z" || body.Status.PrivacyStatus != "private" {
					t.Errorf("unexpected scheduled status: %+v", body.Status)
				}
			},
		},
		{
			name: "publishAt rejects non-private without explicit private",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithPublishAt(new("2026-08-18T15:00:00Z")),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public"}}]}`,
			verify: func(r *http.Request) {
				if r.Method == http.MethodPut {
					t.Error("expected no update request when scheduling a non-private video")
				}
			},
			wantErr: true,
		},
		{
			name: "embeddable, containsSyntheticMedia, recordingDate",
			opts: []Option{
				WithIds([]string{"video-id"}),
				WithEmbeddable(new(true)),
				WithContainsSyntheticMedia(new(true)),
				WithRecordingDate(new("2024-01-01T00:00:00Z")),
				WithMaxResults(1),
			},
			getResponse: `{"items":[{"id":"video-id","snippet":{"title":"Old Title"},"status":{"privacyStatus":"public"}}]}`,
			verify: func(r *http.Request) {
				if r.Method != http.MethodPut {
					return
				}
				if !strings.Contains(r.URL.Query().Get("part"), "recordingDetails") {
					t.Errorf("expected part to contain recordingDetails, got %s", r.URL.Query().Get("part"))
				}
				var body youtube.Video
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Fatalf("failed to decode update body: %v", err)
				}
				if !body.Status.Embeddable || !body.Status.ContainsSyntheticMedia || body.RecordingDetails == nil || body.RecordingDetails.RecordingDate != "2024-01-01T00:00:00Z" {
					t.Errorf("unexpected update body: %+v %+v", body.Status, body.RecordingDetails)
				}
			},
		},
		{
			name:        "not found",
			opts:        []Option{WithIds([]string{"missing"}), WithTitle("X"), WithMaxResults(1)},
			getResponse: `{"items":[]}`,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.verify != nil {
					tt.verify(r)
				}
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, tt.getResponse)
					return
				}
				_, _ = io.WriteString(w, `{"id":"video-id","snippet":{"title":"Updated Title"},"status":{"privacyStatus":"public"}}`)
			}))

			v := NewVideo(append([]Option{WithService(svc)}, tt.opts...)...)
			if err := v.Update(&bytes.Buffer{}); (err != nil) != tt.wantErr {
				t.Errorf("Video.Update() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	t.Run("does not return early after update on thumbnail error", func(t *testing.T) {
		var sawPlaylistInsert bool
		svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(r.URL.Path, "/playlistItems") {
				sawPlaylistInsert = true
				_, _ = io.WriteString(w, `{"id":"playlist-item-id"}`)
				return
			}
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, `{"items":[{"id":"video-id","snippet":{"title":"Old title","description":"Description","channelId":"channel-id","categoryId":"22"},"status":{"privacyStatus":"public"}}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"video-id","snippet":{"title":"New title","description":"Description","channelId":"channel-id"},"status":{"privacyStatus":"public"}}`)
		}))

		v := NewVideo(
			WithService(svc),
			WithIds([]string{"video-id"}),
			WithMaxResults(1),
			WithTitle("New title"),
			WithThumbnail("missing.jpg"),
			WithPlaylistId("playlist-id"),
		)
		var buf bytes.Buffer
		err := v.Update(&buf)
		if !errors.Is(err, errSetThumbnail) {
			t.Errorf("Video.Update() error = %v, want errSetThumbnail", err)
		}
		if !sawPlaylistInsert {
			t.Error("Video.Update() returned before inserting playlist item")
		}
		if !strings.Contains(buf.String(), "Video updated: video-id") {
			t.Errorf("Video.Update() output = %q, want final update output", buf.String())
		}
	})
}

func TestVideo_Update_FalseStatusFields(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status string
		opts   []Option
	}{
		{
			name:   "preserve existing false values",
			status: `{"embeddable":false,"publicStatsViewable":false,"selfDeclaredMadeForKids":false,"containsSyntheticMedia":false}`,
		},
		{
			name:   "explicit false overrides true",
			status: `{"embeddable":true,"publicStatsViewable":false,"selfDeclaredMadeForKids":false,"containsSyntheticMedia":true}`,
			opts:   []Option{WithEmbeddable(new(false)), WithContainsSyntheticMedia(new(false))},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var body struct {
				Status map[string]any `json:"status"`
			}
			svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = io.WriteString(w, `{"items":[{"id":"video-id","snippet":{"title":"Old title","categoryId":"22"},"status":`+tt.status+`}]}`)
					return
				}
				if err := json.UnmarshalRead(r.Body, &body); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_, _ = io.WriteString(w, `{"id":"video-id"}`)
			}))
			opts := append([]Option{WithService(svc), WithIds([]string{"video-id"}), WithMaxResults(1), WithTitle("New title"), WithOutput("silent")}, tt.opts...)
			if err := NewVideo(opts...).Update(io.Discard); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"embeddable", "publicStatsViewable", "selfDeclaredMadeForKids", "containsSyntheticMedia"} {
				if value, present := body.Status[field]; !present || value != false {
					t.Errorf("status.%s must be present and false, got %v (present=%v)", field, value, present)
				}
			}
		})
	}
}

func TestVideo_Rate(t *testing.T) {
	var gotIDs []string
	svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		q := r.URL.Query()
		if q.Get("rating") != "like" {
			t.Errorf("expected rating=like, got %s", q.Get("rating"))
		}
		gotIDs = append(gotIDs, q.Get("id"))
		w.WriteHeader(http.StatusNoContent)
	}))

	v := NewVideo(WithService(svc), WithIds([]string{"video-1", "video-2"}), WithRating("like"))
	if err := v.Rate(&bytes.Buffer{}); err != nil {
		t.Fatalf("Video.Rate() error = %v", err)
	}
	if !slices.Equal(gotIDs, []string{"video-1", "video-2"}) {
		t.Errorf("Video.Rate() got IDs = %v, want [video-1 video-2]", gotIDs)
	}
}

func TestVideo_GetRating(t *testing.T) {
	svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("id") != "video-id" {
			t.Errorf("expected id=video-id, got %s", q.Get("id"))
		}
		if q.Get("onBehalfOfContentOwner") != "owner-id" {
			t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[{"videoId":"video-id","rating":"like"}]}`)
	}))

	v := NewVideo(WithService(svc), WithIds([]string{"video-id"}), WithOBOCO("owner-id"), WithOutput("table"))
	var buf bytes.Buffer
	if err := v.GetRating(&buf); err != nil {
		t.Fatalf("Video.GetRating() error = %v", err)
	}
	if buf.Len() == 0 {
		t.Error("Video.GetRating() output is empty")
	}
}

func TestVideo_Delete(t *testing.T) {
	var gotIDs []string
	svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		q := r.URL.Query()
		if q.Get("onBehalfOfContentOwner") != "owner-id" {
			t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", q.Get("onBehalfOfContentOwner"))
		}
		gotIDs = append(gotIDs, q.Get("id"))
		w.WriteHeader(http.StatusNoContent)
	}))

	v := NewVideo(WithService(svc), WithIds([]string{"video-1", "video-2"}), WithOBOCO("owner-id"))
	if err := v.Delete(&bytes.Buffer{}); err != nil {
		t.Fatalf("Video.Delete() error = %v", err)
	}
	if !slices.Equal(gotIDs, []string{"video-1", "video-2"}) {
		t.Errorf("Video.Delete() got IDs = %v, want [video-1 video-2]", gotIDs)
	}
}

func TestVideo_ReportAbuse(t *testing.T) {
	var count int
	svc := common.NewTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if got := r.URL.Query().Get("onBehalfOfContentOwner"); got != "owner-id" {
			t.Errorf("expected onBehalfOfContentOwner=owner-id, got %s", got)
		}
		count++
		w.WriteHeader(http.StatusNoContent)
	}))

	v := NewVideo(
		WithService(svc),
		WithIds([]string{"video-1", "video-2"}),
		WithReasonId("reason-id"),
		WithComments("spam"),
		WithLanguage(new("en")),
		WithSecondaryReasonId("secondary-reason"),
		WithOBOCO("owner-id"),
	)
	if err := v.ReportAbuse(&bytes.Buffer{}); err != nil {
		t.Fatalf("Video.ReportAbuse() error = %v", err)
	}
	if count != 2 {
		t.Errorf("Video.ReportAbuse() called %d times, want 2", count)
	}
}
