// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"encoding/json/jsontext"
	"fmt"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analyticsGroup"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	insertTool    = "analyticsGroup-insert"
	insertConfirm = "Create analytics group: %s"
	insertShort   = "Create a YouTube Analytics group"
	insertLong    = "Create a YouTube Analytics group. Use this tool to create a group of videos, playlists, channels, or assets."
	insertExample = `  # Create a video analytics group
  yutu analyticsGroup insert --title 'Tutorial Series' --itemType 'youtube#video'
  # Create a playlist analytics group and output JSON
  yutu analyticsGroup insert --title 'Top Playlists' --itemType 'youtube#playlist' --output json`
)

var insertInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"title", "item_type"},
	Properties: map[string]*jsonschema.Schema{
		"title": {Type: "string", Description: titleUsage},
		"item_type": {
			Type: "string", Description: itemTypeUsage,
			Enum: []any{
				"youtube#channel", "youtube#playlist",
				"youtube#video", "youtubePartner#asset",
			},
		},
		"on_behalf_of_content_owner": {Type: "string", Description: pkg.OBOCOUsage},
		"output": {
			Type: "string", Enum: []any{"json", "yaml", "silent"},
			Description: pkg.SilentUsage, Default: jsontext.Value(`"json"`),
		},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: insertTool, Title: insertShort, Description: insertLong,
			InputSchema: insertInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  false,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    false,
			},
		}, cobramcp.GenToolHandlerWithMRTR(
			insertTool, cobramcp.ConfirmThen(
				func(input analyticsGroup.AnalyticsGroup) string {
					return fmt.Sprintf(insertConfirm, input.Title)
				},
				func(input analyticsGroup.AnalyticsGroup, w io.Writer) error {
					return input.Insert(w)
				},
			),
		),
	)
	analyticsGroupCmd.AddCommand(newInsertCmd())
}

type insertOpts struct {
	title    string
	itemType string
	oboco    string
	output   string
	yes      bool
}

func (o *insertOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVarP(&o.title, "title", "t", "", titleUsage)
	c.Flags().StringVar(&o.itemType, "itemType", "", itemTypeUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().StringVarP(&o.output, "output", "o", "", pkg.SilentUsage)
	c.Flags().BoolVar(&o.yes, "yes", false, pkg.ConfirmedUsage)
	_ = c.MarkFlagRequired("title")
	_ = c.MarkFlagRequired("itemType")
}

func (o *insertOpts) build() *analyticsGroup.AnalyticsGroup {
	return analyticsGroup.NewAnalyticsGroup(
		analyticsGroup.WithTitle(o.title),
		analyticsGroup.WithItemType(o.itemType),
		analyticsGroup.WithOBOCO(o.oboco),
		analyticsGroup.WithOutput(o.output),
	).(*analyticsGroup.AnalyticsGroup)
}

func newInsertCmd() *cobra.Command {
	var opts insertOpts

	c := &cobra.Command{
		Use:     "insert",
		Short:   insertShort,
		Long:    insertLong,
		Example: insertExample,
		PreRunE: func(c *cobra.Command, _ []string) error {
			return utils.ConfirmPreRun(
				c, opts.yes, fmt.Sprintf(insertConfirm, opts.title),
			)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().Insert(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
