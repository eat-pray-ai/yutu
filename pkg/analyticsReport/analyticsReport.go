// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsReport

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/jedib0t/go-pretty/v6/table"
	"google.golang.org/api/youtubeanalytics/v2"
)

type AnalyticsReport struct {
	common.Fields
	Ids                          string   `yaml:"ids" json:"ids,omitempty"`
	StartDate                    string   `yaml:"start_date" json:"start_date,omitempty"`
	EndDate                      string   `yaml:"end_date" json:"end_date,omitempty"`
	Metrics                      []string `yaml:"metrics" json:"metrics,omitempty"`
	Dimensions                   []string `yaml:"dimensions" json:"dimensions,omitempty"`
	Filters                      string   `yaml:"filters" json:"filters,omitempty"`
	Sort                         []string `yaml:"sort" json:"sort,omitempty"`
	Currency                     string   `yaml:"currency" json:"currency,omitempty"`
	StartIndex                   int64    `yaml:"start_index" json:"start_index,omitzero"`
	IncludeHistoricalChannelData *bool    `yaml:"include_historical_channel_data" json:"include_historical_channel_data,omitzero"`
}

type IAnalyticsReport interface {
	Get() (*youtubeanalytics.QueryResponse, error)
	Query(io.Writer) error
}

type Option func(*AnalyticsReport)

func NewAnalyticsReport(opts ...Option) IAnalyticsReport {
	r := &AnalyticsReport{Fields: common.Fields{}}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *AnalyticsReport) Get() (*youtubeanalytics.QueryResponse, error) {
	if err := r.EnsureAnalyticsService(); err != nil {
		return nil, err
	}

	call := r.AnalyticsService.Reports.Query().
		Ids(r.Ids).
		StartDate(r.StartDate).
		EndDate(r.EndDate).
		Metrics(strings.Join(r.Metrics, ","))

	if len(r.Dimensions) > 0 {
		call = call.Dimensions(strings.Join(r.Dimensions, ","))
	}
	if r.Filters != "" {
		call = call.Filters(r.Filters)
	}
	if len(r.Sort) > 0 {
		call = call.Sort(strings.Join(r.Sort, ","))
	}
	if r.Currency != "" {
		call = call.Currency(r.Currency)
	}
	if r.MaxResults > 0 && r.MaxResults < math.MaxInt64 {
		call = call.MaxResults(r.MaxResults)
	}
	if r.StartIndex > 0 {
		call = call.StartIndex(r.StartIndex)
	}
	if r.IncludeHistoricalChannelData != nil {
		call = call.IncludeHistoricalChannelData(*r.IncludeHistoricalChannelData)
	}

	res, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("query analytics report: %w", err)
	}
	return res, nil
}

func (r *AnalyticsReport) Query(writer io.Writer) error {
	res, err := r.Get()
	if err != nil {
		return err
	}

	switch r.Output {
	case "json":
		return utils.PrintJSON(res, writer)
	case "yaml":
		return utils.PrintYAML(res, writer)
	case "table":
		tb := table.NewWriter()
		tb.SetStyle(pkg.TableStyle)
		header := make(table.Row, len(res.ColumnHeaders))
		for i, col := range res.ColumnHeaders {
			header[i] = col.Name
		}
		tb.AppendHeader(header)
		for _, row := range res.Rows {
			tRow := make(table.Row, len(row))
			for i, cell := range row {
				tRow[i] = formatCell(cell)
			}
			tb.AppendRow(tRow)
		}
		_, err := fmt.Fprint(writer, tb.Render())
		return err
	default:
		return nil
	}
}

func formatCell(v any) any {
	if f, ok := v.(float64); ok && math.Trunc(f) == f && math.Abs(f) < 1e15 {
		return int64(f)
	}
	return v
}

func WithIds(ids string) Option {
	return func(r *AnalyticsReport) {
		r.Ids = ids
	}
}

func WithStartDate(startDate string) Option {
	return func(r *AnalyticsReport) {
		r.StartDate = startDate
	}
}

func WithEndDate(endDate string) Option {
	return func(r *AnalyticsReport) {
		r.EndDate = endDate
	}
}

func WithMetrics(metrics []string) Option {
	return func(r *AnalyticsReport) {
		r.Metrics = metrics
	}
}

func WithDimensions(dimensions []string) Option {
	return func(r *AnalyticsReport) {
		r.Dimensions = dimensions
	}
}

func WithFilters(filters string) Option {
	return func(r *AnalyticsReport) {
		r.Filters = filters
	}
}

func WithSort(sort []string) Option {
	return func(r *AnalyticsReport) {
		r.Sort = sort
	}
}

func WithCurrency(currency string) Option {
	return func(r *AnalyticsReport) {
		r.Currency = currency
	}
}

func WithMaxResults(maxResults int64) Option {
	return func(r *AnalyticsReport) {
		if maxResults > 0 {
			r.MaxResults = maxResults
		}
	}
}

func WithStartIndex(startIndex int64) Option {
	return func(r *AnalyticsReport) {
		if startIndex > 0 {
			r.StartIndex = startIndex
		}
	}
}

func WithIncludeHistoricalChannelData(include *bool) Option {
	return func(r *AnalyticsReport) {
		if include != nil {
			r.IncludeHistoricalChannelData = include
		}
	}
}

var (
	WithOutput           = common.WithOutput[*AnalyticsReport]
	WithAnalyticsService = common.WithAnalyticsService[*AnalyticsReport]
	WithContext          = common.WithContext[*AnalyticsReport]
)
