// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsReport

import (
	"encoding/json/jsontext"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analyticsReport"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	queryTool    = "analyticsReport-query"
	queryShort   = "Query YouTube Analytics reports"
	queryLong    = "Query YouTube Analytics reports. Use this tool to retrieve channel, video, traffic source, audience, and revenue analytics via YouTube Analytics API v2."
	queryExample = `  # Query channel views and watch time for a date range
  yutu analyticsReport query --startDate 2026-01-01 --endDate 2026-01-31 --metrics views,estimatedMinutesWatched,averageViewDuration,subscribersGained
  # Query top 10 videos by views in JSON format
  yutu analyticsReport query --startDate 2026-01-01 --endDate 2026-01-31 --dimensions video --metrics views,estimatedMinutesWatched,likes --sort -views --maxResults 10 --output json
  # Query traffic sources for a specific video
  yutu analyticsReport query --startDate 2026-01-01 --endDate 2026-01-31 --dimensions insightTrafficSourceType --metrics views --filters 'video==dQw4w9WgXcQ' --sort -views`
)

var queryInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"start_date", "end_date", "metrics"},
	Properties: map[string]*jsonschema.Schema{
		"ids": {
			Type: "string", Description: idsUsage,
			Default: jsontext.Value(`"channel==MINE"`),
		},
		"start_date": {Type: "string", Description: startUsage},
		"end_date":   {Type: "string", Description: endUsage},
		"metrics": {
			Type: "array", Description: metricsUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"dimensions": {
			Type: "array", Description: dimsUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"filters": {Type: "string", Description: filtersUsage},
		"sort": {
			Type: "array", Description: sortUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"currency": {Type: "string", Description: currUsage},
		"max_results": {
			Type: "number", Description: mrUsage,
			Minimum: new(float64(1)),
		},
		"start_index": {
			Type: "number", Description: siUsage,
			Minimum: new(float64(1)),
		},
		"include_historical_channel_data": {
			Type: "boolean", Description: ihcdUsage,
		},
		"output": {
			Type: "string", Enum: []any{"json", "yaml", "table"},
			Description: pkg.TableUsage, Default: jsontext.Value(`"json"`),
		},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: queryTool, Title: queryShort, Description: queryLong,
			InputSchema: queryInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    true,
			},
		}, cobramcp.GenToolHandler(
			queryTool, func(input analyticsReport.AnalyticsReport, writer io.Writer) error {
				if input.Ids == "" {
					input.Ids = "channel==MINE"
				}
				return input.Query(writer)
			},
		),
	)
	analyticsReportCmd.AddCommand(newQueryCmd())
}

type queryOpts struct {
	ids                          string
	startDate                    string
	endDate                      string
	metrics                      []string
	dimensions                   []string
	filters                      string
	sort                         []string
	currency                     string
	maxResults                   int64
	startIndex                   int64
	includeHistoricalChannelData bool
	output                       string
}

func (o *queryOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVar(&o.ids, "ids", "channel==MINE", idsUsage)
	c.Flags().StringVar(&o.startDate, "startDate", "", startUsage)
	c.Flags().StringVar(&o.endDate, "endDate", "", endUsage)
	c.Flags().StringSliceVar(&o.metrics, "metrics", nil, metricsUsage)
	c.Flags().StringSliceVar(&o.dimensions, "dimensions", nil, dimsUsage)
	c.Flags().StringVar(&o.filters, "filters", "", filtersUsage)
	c.Flags().StringSliceVar(&o.sort, "sort", nil, sortUsage)
	c.Flags().StringVar(&o.currency, "currency", "", currUsage)
	c.Flags().Int64VarP(&o.maxResults, "maxResults", "n", 0, mrUsage)
	c.Flags().Int64Var(&o.startIndex, "startIndex", 0, siUsage)
	c.Flags().BoolVar(
		&o.includeHistoricalChannelData, "includeHistoricalChannelData", false, ihcdUsage,
	)
	c.Flags().StringVarP(&o.output, "output", "o", "table", pkg.TableUsage)
	_ = c.MarkFlagRequired("startDate")
	_ = c.MarkFlagRequired("endDate")
	_ = c.MarkFlagRequired("metrics")
}

func (o *queryOpts) build(f *pflag.FlagSet) *analyticsReport.AnalyticsReport {
	return analyticsReport.NewAnalyticsReport(
		analyticsReport.WithIds(o.ids),
		analyticsReport.WithStartDate(o.startDate),
		analyticsReport.WithEndDate(o.endDate),
		analyticsReport.WithMetrics(o.metrics),
		analyticsReport.WithDimensions(o.dimensions),
		analyticsReport.WithFilters(o.filters),
		analyticsReport.WithSort(o.sort),
		analyticsReport.WithCurrency(o.currency),
		analyticsReport.WithMaxResults(o.maxResults),
		analyticsReport.WithStartIndex(o.startIndex),
		utils.OptIfChanged(
			f, "includeHistoricalChannelData", &o.includeHistoricalChannelData,
			analyticsReport.WithIncludeHistoricalChannelData,
		),
		analyticsReport.WithOutput(o.output),
	).(*analyticsReport.AnalyticsReport)
}

func newQueryCmd() *cobra.Command {
	var opts queryOpts

	c := &cobra.Command{
		Use:     "query",
		Short:   queryShort,
		Long:    queryLong,
		Example: queryExample,
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build(c.Flags()).Query(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
