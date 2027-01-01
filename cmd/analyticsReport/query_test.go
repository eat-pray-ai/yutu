// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsReport

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

func TestQueryOpts_Build(t *testing.T) {
	t.Run("omitted optional flags remain unset", func(t *testing.T) {
		var opts queryOpts
		c := &cobra.Command{}
		opts.bindFlags(c)
		if err := c.ParseFlags([]string{
			"--startDate", "2026-12-01",
			"--endDate", "2026-12-31",
			"--metrics", "views,likes",
		}); err != nil {
			t.Fatalf("ParseFlags() error = %v", err)
		}

		got := opts.build(c.Flags())
		if got.Ids != "channel==MINE" {
			t.Errorf("Ids = %q, want channel==MINE", got.Ids)
		}
		if got.StartDate != "2026-12-01" || got.EndDate != "2026-12-31" {
			t.Errorf("dates = %q..%q", got.StartDate, got.EndDate)
		}
		if !slices.Equal(got.Metrics, []string{"views", "likes"}) {
			t.Errorf("Metrics = %v", got.Metrics)
		}
		if got.IncludeHistoricalChannelData != nil {
			t.Errorf("IncludeHistoricalChannelData = %v, want nil", *got.IncludeHistoricalChannelData)
		}
	})

	t.Run("explicit optional flags populated", func(t *testing.T) {
		var opts queryOpts
		c := &cobra.Command{}
		opts.bindFlags(c)
		if err := c.ParseFlags([]string{
			"--ids", "channel==UC123",
			"--startDate", "2026-12-01",
			"--endDate", "2026-12-31",
			"--metrics", "views",
			"--dimensions", "video",
			"--sort", "-views",
			"--maxResults", "10",
			"--includeHistoricalChannelData",
			"--output", "json",
		}); err != nil {
			t.Fatalf("ParseFlags() error = %v", err)
		}

		got := opts.build(c.Flags())
		if got.Ids != "channel==UC123" || got.MaxResults != 10 || got.Output != "json" {
			t.Errorf("unexpected report options: %+v", got)
		}
		if got.IncludeHistoricalChannelData == nil || !*got.IncludeHistoricalChannelData {
			t.Errorf("IncludeHistoricalChannelData = %v, want true", got.IncludeHistoricalChannelData)
		}
	})
}
