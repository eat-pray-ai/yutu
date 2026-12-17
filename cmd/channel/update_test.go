// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package channel

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

// The handle (custom URL) cannot be changed through the YouTube API, so
// channel update must not offer it on the CLI or in the MCP tool schema.
func TestUpdate_DoesNotOfferCustomUrl(t *testing.T) {
	c := newUpdateCmd()
	if f := c.Flags().Lookup("customUrl"); f != nil {
		t.Errorf("channel update still has a --customUrl flag")
	}
	if _, ok := updateInSchema.Properties["custom_url"]; ok {
		t.Errorf("channel update MCP schema still has custom_url")
	}
}

func TestUpdateOpts_Build(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantKeywords []string
		wantDesc     *string
	}{
		{
			// Omitted optional flags must reach Update as nil, or an unrelated update
			// (say, only --description) overwrites the channel's keywords.
			name:         "omits unchanged keywords",
			args:         []string{"--id", "channel-id", "--description", "d"},
			wantKeywords: nil,
			wantDesc:     new("d"),
		},
		{
			name:         "keywords are comma-separated",
			args:         []string{"--id", "channel-id", "--keywords", "AI agents,MCP"},
			wantKeywords: []string{"AI agents", "MCP"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts updateOpts
			c := &cobra.Command{}
			opts.bindFlags(c)
			if err := c.ParseFlags(tt.args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			got := opts.build(c.Flags())
			if (got.Keywords == nil) != (tt.wantKeywords == nil) || !slices.Equal(got.Keywords, tt.wantKeywords) {
				t.Errorf("Keywords = %#v, want %#v", got.Keywords, tt.wantKeywords)
			}
			if tt.wantDesc != nil && (got.Description == nil || *got.Description != *tt.wantDesc) {
				t.Errorf("Description = %v, want %q", got.Description, *tt.wantDesc)
			}
		})
	}
}
