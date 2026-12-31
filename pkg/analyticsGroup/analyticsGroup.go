// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/jedib0t/go-pretty/v6/table"
	"google.golang.org/api/youtubeanalytics/v2"
)

var (
	errGetAnalyticsGroup    = errors.New("get analytics group")
	errInsertAnalyticsGroup = errors.New("insert analytics group")
	errUpdateAnalyticsGroup = errors.New("update analytics group")
	errDeleteAnalyticsGroup = errors.New("delete analytics group")
	errMissingGroupId       = errors.New("group ID is required")
)

type AnalyticsGroup struct {
	common.Fields
	Mine     *bool  `yaml:"mine" json:"mine,omitzero"`
	Title    string `yaml:"title" json:"title,omitempty"`
	ItemType string `yaml:"item_type" json:"item_type,omitempty"`
}

type IAnalyticsGroup interface {
	Get() ([]*youtubeanalytics.Group, error)
	List(io.Writer) error
	Insert(io.Writer) error
	Update(io.Writer) error
	Delete(io.Writer) error
}

type Option func(*AnalyticsGroup)

func NewAnalyticsGroup(opts ...Option) IAnalyticsGroup {
	g := &AnalyticsGroup{Fields: common.Fields{}}
	for _, opt := range opts {
		opt(g)
	}
	return g
}

func (g *AnalyticsGroup) Get() ([]*youtubeanalytics.Group, error) {
	if err := g.EnsureAnalyticsService(); err != nil {
		return nil, err
	}

	var items []*youtubeanalytics.Group
	pageToken := ""
	for {
		call := g.AnalyticsService.Groups.List()
		if len(g.Ids) > 0 {
			call = call.Id(strings.Join(g.Ids, ","))
		}
		if g.Mine != nil {
			call = call.Mine(*g.Mine)
		}
		if g.OBOCO != "" {
			call = call.OnBehalfOfContentOwner(g.OBOCO)
		}
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}

		res, err := call.Do()
		if err != nil {
			return items, fmt.Errorf("%w: %w", errGetAnalyticsGroup, err)
		}
		items = append(items, res.Items...)
		if g.MaxResults > 0 && int64(len(items)) >= g.MaxResults {
			items = items[:g.MaxResults]
			break
		}
		pageToken = res.NextPageToken
		if pageToken == "" || len(res.Items) == 0 {
			break
		}
	}
	return items, nil
}

func (g *AnalyticsGroup) List(writer io.Writer) error {
	groups, err := g.Get()
	if err != nil && groups == nil {
		return err
	}

	return errors.Join(
		err,
		common.PrintList(
			g.Output, groups, writer,
			table.Row{"ID", "Title", "Item Type", "Item Count", "Published At"},
			func(grp *youtubeanalytics.Group) table.Row {
				title, publishedAt := "", ""
				if grp.Snippet != nil {
					title = grp.Snippet.Title
					publishedAt = grp.Snippet.PublishedAt
				}
				itemType := ""
				var itemCount uint64
				if grp.ContentDetails != nil {
					itemType = grp.ContentDetails.ItemType
					itemCount = grp.ContentDetails.ItemCount
				}
				return table.Row{grp.Id, title, itemType, itemCount, publishedAt}
			},
		),
	)
}

func (g *AnalyticsGroup) Insert(writer io.Writer) error {
	if err := g.EnsureAnalyticsService(); err != nil {
		return err
	}

	group := &youtubeanalytics.Group{
		Snippet: &youtubeanalytics.GroupSnippet{
			Title: g.Title,
		},
		ContentDetails: &youtubeanalytics.GroupContentDetails{
			ItemType: g.ItemType,
		},
	}

	call := g.AnalyticsService.Groups.Insert(group)
	if g.OBOCO != "" {
		call = call.OnBehalfOfContentOwner(g.OBOCO)
	}

	res, err := call.Do()
	if err != nil {
		return fmt.Errorf("%w: %w", errInsertAnalyticsGroup, err)
	}

	return common.PrintResult(
		g.Output, res, writer, "Analytics group inserted: %s\n", res.Id,
	)
}

func (g *AnalyticsGroup) Update(writer io.Writer) error {
	if len(g.Ids) == 0 || g.Ids[0] == "" {
		return fmt.Errorf("%w: %w", errUpdateAnalyticsGroup, errMissingGroupId)
	}
	if err := g.EnsureAnalyticsService(); err != nil {
		return err
	}

	group := &youtubeanalytics.Group{
		Id: g.Ids[0],
		Snippet: &youtubeanalytics.GroupSnippet{
			Title: g.Title,
		},
	}

	call := g.AnalyticsService.Groups.Update(group)
	if g.OBOCO != "" {
		call = call.OnBehalfOfContentOwner(g.OBOCO)
	}

	res, err := call.Do()
	if err != nil {
		return fmt.Errorf("%w: %w", errUpdateAnalyticsGroup, err)
	}

	return common.PrintResult(
		g.Output, res, writer, "Analytics group updated: %s\n", res.Id,
	)
}

func (g *AnalyticsGroup) Delete(writer io.Writer) (errs error) {
	if errs = g.EnsureAnalyticsService(); errs != nil {
		return errs
	}

	for _, id := range g.Ids {
		call := g.AnalyticsService.Groups.Delete().Id(id)
		if g.OBOCO != "" {
			call = call.OnBehalfOfContentOwner(g.OBOCO)
		}
		if _, err := call.Do(); err != nil {
			errs = errors.Join(errs, errDeleteAnalyticsGroup, err)
			continue
		}

		_, err := fmt.Fprintf(writer, "Analytics group %s deleted\n", id)
		errs = errors.Join(errs, err)
	}

	return errs
}

func WithMine(mine *bool) Option {
	return func(g *AnalyticsGroup) {
		if mine != nil {
			g.Mine = mine
		}
	}
}

func WithTitle(title string) Option {
	return func(g *AnalyticsGroup) {
		g.Title = title
	}
}

func WithItemType(itemType string) Option {
	return func(g *AnalyticsGroup) {
		g.ItemType = itemType
	}
}

var (
	WithIds              = common.WithIds[*AnalyticsGroup]
	WithMaxResults       = common.WithMaxResults[*AnalyticsGroup]
	WithOBOCO            = common.WithOBOCO[*AnalyticsGroup]
	WithOutput           = common.WithOutput[*AnalyticsGroup]
	WithAnalyticsService = common.WithAnalyticsService[*AnalyticsGroup]
	WithContext          = common.WithContext[*AnalyticsGroup]
)
