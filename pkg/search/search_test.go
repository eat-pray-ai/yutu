// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package search

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/youtube/v3"
)

func TestNewSearch(t *testing.T) {
	svc := &youtube.Service{}

	tests := []struct {
		name string
		opts []Option
		want ISearch[youtube.SearchResult]
	}{
		{
			name: "with all options",
			opts: []Option{
				WithChannelId("channel123"),
				WithChannelType("any"),
				WithEventType("live"),
				WithFor("mine"),
				WithLocation("37.42307,-122.08427"),
				WithLocationRadius("50km"),
				WithMaxResults(50),
				WithOBOCO("owner123"),
				WithOrder("relevance"),
				WithPublishedAfter("2024-01-01T00:00:00Z"),
				WithPublishedBefore("2024-12-31T23:59:59Z"),
				WithQ("test search query"),
				WithRegionCode("US"),
				WithRelevanceLanguage("en"),
				WithSafeSearch("moderate"),
				WithTopicId("/m/04rlf"),
				WithTypes([]string{"video", "channel", "playlist"}),
				WithVideoCaption("closedCaption"),
				WithVideoCategoryId("10"),
				WithVideoDefinition("high"),
				WithVideoDimension("2d"),
				WithVideoDuration("medium"),
				WithVideoEmbeddable("true"),
				WithVideoLicense("youtube"),
				WithVideoPaidProductPlacement("true"),
				WithVideoSyndicated("true"),
				WithVideoType("movie"),
				WithParts([]string{"snippet"}),
				WithOutput("json"),
				WithService(svc),
			},
			want: &Search{
				Service:                   svc,
				Parts:                     []string{"snippet"},
				Output:                    "json",
				MaxResults:                50,
				ChannelId:                 "channel123",
				OBOCO:                     "owner123",
				ChannelType:               "any",
				EventType:                 "live",
				For:                       "mine",
				Location:                  "37.42307,-122.08427",
				LocationRadius:            "50km",
				Order:                     "relevance",
				PublishedAfter:            "2024-01-01T00:00:00Z",
				PublishedBefore:           "2024-12-31T23:59:59Z",
				Q:                         "test search query",
				RegionCode:                "US",
				RelevanceLanguage:         "en",
				SafeSearch:                "moderate",
				TopicId:                   "/m/04rlf",
				Types:                     []string{"video", "channel", "playlist"},
				VideoCaption:              "closedCaption",
				VideoCategoryId:           "10",
				VideoDefinition:           "high",
				VideoDimension:            "2d",
				VideoDuration:             "medium",
				VideoEmbeddable:           "true",
				VideoLicense:              "youtube",
				VideoPaidProductPlacement: "true",
				VideoSyndicated:           "true",
				VideoType:                 "movie",
			},
		},
		{
			name: "with no options",
			want: &Search{},
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				if got := NewSearch(tt.opts...); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s\nNewSearch() = %v\nwant %v", tt.name, got, tt.want)
				}
			},
		)
	}
}

func TestSearch_Get(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		verify  func(*http.Request)
		wantLen int
	}{
		{
			name: "with query, channel, types, owner, and filters",
			opts: []Option{
				WithQ("test query"),
				WithChannelId("channel-id"),
				WithChannelType("any"),
				WithTypes([]string{"video", "playlist"}),
				WithOBOCO("owner-id"),
				WithOrder("date"),
				WithLocation("37.42307,-122.08427"),
				WithLocationRadius("10km"),
				WithEventType("live"),
				WithPublishedAfter("2024-01-01T00:00:00Z"),
				WithPublishedBefore("2024-12-31T00:00:00Z"),
				WithRegionCode("US"),
				WithRelevanceLanguage("en"),
				WithSafeSearch("strict"),
				WithTopicId("/m/04rlf"),
				WithVideoCaption("closedCaption"),
				WithVideoCategoryId("10"),
				WithVideoDefinition("high"),
				WithVideoDimension("2d"),
				WithVideoDuration("long"),
				WithVideoEmbeddable("true"),
				WithVideoLicense("creativeCommon"),
				WithVideoPaidProductPlacement("true"),
				WithVideoSyndicated("true"),
				WithVideoType("movie"),
				WithMaxResults(1),
			},
			verify: func(r *http.Request) {
				q := r.URL.Query()
				for k, want := range map[string]string{
					"q":                         "test query",
					"channelId":                 "channel-id",
					"channelType":               "any",
					"onBehalfOfContentOwner":    "owner-id",
					"order":                     "date",
					"location":                  "37.42307,-122.08427",
					"locationRadius":            "10km",
					"eventType":                 "live",
					"publishedAfter":            "2024-01-01T00:00:00Z",
					"publishedBefore":           "2024-12-31T00:00:00Z",
					"regionCode":                "US",
					"relevanceLanguage":         "en",
					"safeSearch":                "strict",
					"topicId":                   "/m/04rlf",
					"videoCaption":              "closedCaption",
					"videoCategoryId":           "10",
					"videoDefinition":           "high",
					"videoDimension":            "2d",
					"videoDuration":             "long",
					"videoEmbeddable":           "true",
					"videoLicense":              "creativeCommon",
					"videoPaidProductPlacement": "true",
					"videoSyndicated":           "true",
					"videoType":                 "movie",
				} {
					if got := q.Get(k); got != want {
						t.Errorf("expected %s=%s, got %s", k, want, got)
					}
				}
				joined := strings.Join(q["type"], ",")
				if !strings.Contains(joined, "video") || !strings.Contains(joined, "playlist") {
					t.Errorf("expected type to contain video and playlist, got %v", q["type"])
				}
			},
			wantLen: 1,
		},
		{
			name: "for mine",
			opts: []Option{WithFor("mine"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("forMine") != "true" {
					t.Errorf("expected forMine=true, got %s", r.URL.Query().Get("forMine"))
				}
			},
			wantLen: 1,
		},
		{
			name: "for developer",
			opts: []Option{WithFor("developer"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("forDeveloper") != "true" {
					t.Errorf("expected forDeveloper=true, got %s", r.URL.Query().Get("forDeveloper"))
				}
			},
			wantLen: 1,
		},
		{
			name: "for contentOwner",
			opts: []Option{WithFor("contentOwner"), WithMaxResults(1)},
			verify: func(r *http.Request) {
				if r.URL.Query().Get("forContentOwner") != "true" {
					t.Errorf("expected forContentOwner=true, got %s", r.URL.Query().Get("forContentOwner"))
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
								w, `{"items":[{"id":{"videoId":"video-1"},"snippet":{"title":"Video 1"}}]}`,
							)
						},
					),
				)

				s := NewSearch(append([]Option{WithService(svc)}, tt.opts...)...)
				got, err := s.Get()
				if err != nil {
					t.Fatalf("Search.Get() error = %v", err)
				}
				if len(got) != tt.wantLen {
					t.Errorf("Search.Get() got length = %d, want %d", len(got), tt.wantLen)
				}
			},
		)
	}
}

func TestSearch_List(t *testing.T) {
	common.RunListTest(
		t,
		`{
			"items": [
				{"id": {"kind": "youtube#video", "videoId": "video-1"}, "snippet": {"title": "Video 1"}},
				{"id": {"kind": "youtube#channel", "channelId": "channel-1"}, "snippet": {"title": "Channel 1"}},
				{"id": {"kind": "youtube#playlist", "playlistId": "playlist-1"}, "snippet": {"title": "Playlist 1"}}
			]
		}`,
		func(svc *youtube.Service, output string) func(io.Writer) error {
			s := NewSearch(
				WithService(svc),
				WithOutput(output),
				WithQ("test"),
				WithMaxResults(3),
			)
			return s.List
		},
	)
}
