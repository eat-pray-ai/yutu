// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsReport

import (
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/spf13/cobra"
)

const (
	short        = "Manage YouTube Analytics reports"
	long         = "Manage YouTube Analytics reports. Use this tool to query channel, video, and content owner analytics reports."
	idsUsage     = "Identifies the YouTube channel or content owner for which you are retrieving YouTube Analytics data (e.g. channel==MINE, channel==UC..., contentOwner==...)"
	startUsage   = "Start date for fetching YouTube Analytics data (YYYY-MM-DD)"
	endUsage     = "End date for fetching YouTube Analytics data (YYYY-MM-DD)"
	metricsUsage = "Comma-separated list of YouTube Analytics metrics (e.g. views,estimatedMinutesWatched,averageViewDuration,likes,subscribersGained)"
	dimsUsage    = "Comma-separated list of YouTube Analytics dimensions (e.g. day,video,insightTrafficSourceType,country,deviceType)"
	filtersUsage = "Semicolon-separated list of filters (e.g. video==abc123;country==US)"
	sortUsage    = "Comma-separated list of dimensions or metrics that determine the sort order (prefix with - for descending, e.g. -views)"
	currUsage    = "Currency to which financial metrics should be converted (ISO 4217 3-letter code, e.g. USD)"
	mrUsage      = "Maximum number of rows to include in the response"
	siUsage      = "1-based index of the first entity to retrieve"
	ihcdUsage    = "Include historical channel data for content owner reports"
)

var analyticsReportCmd = &cobra.Command{
	Use:   "analyticsReport",
	Short: short,
	Long:  long,
	Run: func(c *cobra.Command, _ []string) {
		_ = c.Help()
	},
}

func init() {
	cmd.RootCmd.AddCommand(analyticsReportCmd)
}
