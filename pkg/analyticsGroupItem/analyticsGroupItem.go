// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"errors"
	"fmt"
	"io"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/jedib0t/go-pretty/v6/table"
	"google.golang.org/api/youtubeanalytics/v2"
)

var (
	errGetAnalyticsGroupItem    = errors.New("get analytics group item")
	errInsertAnalyticsGroupItem = errors.New("insert analytics group item")
	errDeleteAnalyticsGroupItem = errors.New("delete analytics group item")
)

type AnalyticsGroupItem struct {
	common.Fields
	GroupId      string `yaml:"group_id" json:"group_id,omitempty"`
	ResourceId   string `yaml:"resource_id" json:"resource_id,omitempty"`
	ResourceKind string `yaml:"resource_kind" json:"resource_kind,omitempty"`
}

type IAnalyticsGroupItem interface {
	Get() ([]*youtubeanalytics.GroupItem, error)
	List(io.Writer) error
	Insert(io.Writer) error
	Delete(io.Writer) error
}

type Option func(*AnalyticsGroupItem)

func NewAnalyticsGroupItem(opts ...Option) IAnalyticsGroupItem {
	gi := &AnalyticsGroupItem{Fields: common.Fields{}}
	for _, opt := range opts {
		opt(gi)
	}
	return gi
}

func (gi *AnalyticsGroupItem) Get() ([]*youtubeanalytics.GroupItem, error) {
	if err := gi.EnsureAnalyticsService(); err != nil {
		return nil, err
	}

	call := gi.AnalyticsService.GroupItems.List().GroupId(gi.GroupId)
	if gi.OBOCO != "" {
		call = call.OnBehalfOfContentOwner(gi.OBOCO)
	}

	res, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errGetAnalyticsGroupItem, err)
	}
	items := res.Items
	if gi.MaxResults > 0 && int64(len(items)) > gi.MaxResults {
		items = items[:gi.MaxResults]
	}
	return items, nil
}

func (gi *AnalyticsGroupItem) List(writer io.Writer) error {
	items, err := gi.Get()
	if err != nil {
		return err
	}

	return common.PrintList(
		gi.Output, items, writer,
		table.Row{"ID", "Group ID", "Resource Kind", "Resource ID"},
		func(item *youtubeanalytics.GroupItem) table.Row {
			kind, resId := "", ""
			if item.Resource != nil {
				kind = item.Resource.Kind
				resId = item.Resource.Id
			}
			return table.Row{item.Id, item.GroupId, kind, resId}
		},
	)
}

func (gi *AnalyticsGroupItem) Insert(writer io.Writer) error {
	if err := gi.EnsureAnalyticsService(); err != nil {
		return err
	}

	item := &youtubeanalytics.GroupItem{
		GroupId: gi.GroupId,
		Resource: &youtubeanalytics.GroupItemResource{
			Id:   gi.ResourceId,
			Kind: gi.ResourceKind,
		},
	}

	call := gi.AnalyticsService.GroupItems.Insert(item)
	if gi.OBOCO != "" {
		call = call.OnBehalfOfContentOwner(gi.OBOCO)
	}

	res, err := call.Do()
	if err != nil {
		return fmt.Errorf("%w: %w", errInsertAnalyticsGroupItem, err)
	}

	return common.PrintResult(
		gi.Output, res, writer, "Analytics group item inserted: %s\n", res.Id,
	)
}

func (gi *AnalyticsGroupItem) Delete(writer io.Writer) (errs error) {
	if errs = gi.EnsureAnalyticsService(); errs != nil {
		return errs
	}

	for _, id := range gi.Ids {
		call := gi.AnalyticsService.GroupItems.Delete().Id(id)
		if gi.OBOCO != "" {
			call = call.OnBehalfOfContentOwner(gi.OBOCO)
		}
		if _, err := call.Do(); err != nil {
			errs = errors.Join(errs, errDeleteAnalyticsGroupItem, err)
			continue
		}

		_, err := fmt.Fprintf(writer, "Analytics group item %s deleted\n", id)
		errs = errors.Join(errs, err)
	}

	return errs
}

func WithGroupId(groupId string) Option {
	return func(gi *AnalyticsGroupItem) {
		gi.GroupId = groupId
	}
}

func WithResourceId(resourceId string) Option {
	return func(gi *AnalyticsGroupItem) {
		gi.ResourceId = resourceId
	}
}

func WithResourceKind(resourceKind string) Option {
	return func(gi *AnalyticsGroupItem) {
		gi.ResourceKind = resourceKind
	}
}

var (
	WithIds              = common.WithIds[*AnalyticsGroupItem]
	WithMaxResults       = common.WithMaxResults[*AnalyticsGroupItem]
	WithOBOCO            = common.WithOBOCO[*AnalyticsGroupItem]
	WithOutput           = common.WithOutput[*AnalyticsGroupItem]
	WithAnalyticsService = common.WithAnalyticsService[*AnalyticsGroupItem]
	WithContext          = common.WithContext[*AnalyticsGroupItem]
)
