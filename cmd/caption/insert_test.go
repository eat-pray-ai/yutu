// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package caption

import (
	"testing"

	"github.com/spf13/cobra"
)

// YouTube rejects captions.insert (invalidMetadata) for every value of
// snippet.audioTrackType and snippet.trackKind, so insert must not offer them.
func TestInsert_DoesNotOfferTrackFields(t *testing.T) {
	c := newInsertCmd()
	for _, f := range []string{"audioTrackType", "trackKind"} {
		if c.Flags().Lookup(f) != nil {
			t.Errorf("caption insert still has --%s", f)
		}
	}
	for _, p := range []string{"audio_track_type", "track_kind"} {
		if _, ok := insertInSchema.Properties[p]; ok {
			t.Errorf("MCP insert schema still has %s", p)
		}
	}
}

func TestInsertOpts_Build(t *testing.T) {
	var opts insertOpts
	c := &cobra.Command{}
	opts.bindFlags(c)
	if err := c.ParseFlags([]string{"--file", "sub.srt", "--videoId", "vid", "--isDraft=true"}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	got := opts.build(c.Flags())
	if got.File != "sub.srt" || got.VideoId != "vid" {
		t.Errorf("got File=%q VideoId=%q, want sub.srt/vid", got.File, got.VideoId)
	}
	if got.IsDraft == nil || !*got.IsDraft {
		t.Errorf("IsDraft = %v, want true", got.IsDraft)
	}
	if got.IsCC != nil {
		t.Errorf("unchanged IsCC = %v, want nil", got.IsCC)
	}
}
