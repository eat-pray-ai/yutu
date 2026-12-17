// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package superChatEvent

import (
	"errors"
	"io"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/jedib0t/go-pretty/v6/table"
	"google.golang.org/api/youtube/v3"
)

type SuperChatEvent struct {
	common.Fields
}

type ISuperChatEvent[T any] interface {
	Get() ([]*T, error)
	List(io.Writer) error
}

type Option func(*SuperChatEvent)

func NewSuperChatEvent(opts ...Option) ISuperChatEvent[youtube.SuperChatEvent] {
	s := &SuperChatEvent{Fields: common.Fields{}}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *SuperChatEvent) Get() ([]*youtube.SuperChatEvent, error) {
	if err := s.EnsureService(); err != nil {
		return nil, err
	}
	call := s.Service.SuperChatEvents.List(s.Parts)
	if s.Hl != "" {
		call = call.Hl(s.Hl)
	}

	return common.Paginate(
		&s.Fields, call,
		func(r *youtube.SuperChatEventListResponse) ([]*youtube.SuperChatEvent, string) {
			return r.Items, r.NextPageToken
		}, "get super chat event",
	)
}

func (s *SuperChatEvent) List(writer io.Writer) error {
	events, err := s.Get()
	if err != nil && events == nil {
		return err
	}

	return errors.Join(
		err,
		common.PrintList(
			s.Output, events, writer, table.Row{"ID", "Amount", "Comment", "Supporter"},
			func(e *youtube.SuperChatEvent) table.Row {
				return table.Row{e.Id, e.Snippet.DisplayString, e.Snippet.CommentText, e.Snippet.SupporterDetails.DisplayName}
			},
		),
	)
}

var (
	WithHl         = common.WithHl[*SuperChatEvent]
	WithMaxResults = common.WithMaxResults[*SuperChatEvent]
	WithParts      = common.WithParts[*SuperChatEvent]
	WithOutput     = common.WithOutput[*SuperChatEvent]
	WithService    = common.WithService[*SuperChatEvent]
)
