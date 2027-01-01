// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"encoding/json/jsontext"
	"fmt"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analyticsGroupItem"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	insertTool    = "analyticsGroupItem-insert"
	insertConfirm = "Add resource %s to analytics group %s"
	insertShort   = "Add an item to a YouTube Analytics group"
	insertLong    = "Add an item to a YouTube Analytics group. Use this tool to add a video, playlist, channel, or asset to an Analytics group."
	insertExample = `  # Add a video to an Analytics group
  yutu analyticsGroupItem insert --groupId grp123 --resourceId dQw4w9WgXcQ --resourceKind 'youtube#video'`
)

var insertInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"group_id", "resource_id", "resource_kind"},
	Properties: map[string]*jsonschema.Schema{
		"group_id":    {Type: "string", Description: groupIdUsage},
		"resource_id": {Type: "string", Description: resourceIdUsage},
		"resource_kind": {
			Type: "string", Description: resourceKindUsage,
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
				func(input analyticsGroupItem.AnalyticsGroupItem) string {
					return fmt.Sprintf(insertConfirm, input.ResourceId, input.GroupId)
				},
				func(input analyticsGroupItem.AnalyticsGroupItem, w io.Writer) error {
					return input.Insert(w)
				},
			),
		),
	)
	analyticsGroupItemCmd.AddCommand(newInsertCmd())
}

type insertOpts struct {
	groupId      string
	resourceId   string
	resourceKind string
	oboco        string
	output       string
	yes          bool
}

func (o *insertOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVar(&o.groupId, "groupId", "", groupIdUsage)
	c.Flags().StringVar(&o.resourceId, "resourceId", "", resourceIdUsage)
	c.Flags().StringVar(&o.resourceKind, "resourceKind", "", resourceKindUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().StringVarP(&o.output, "output", "o", "", pkg.SilentUsage)
	c.Flags().BoolVar(&o.yes, "yes", false, pkg.ConfirmedUsage)
	_ = c.MarkFlagRequired("groupId")
	_ = c.MarkFlagRequired("resourceId")
	_ = c.MarkFlagRequired("resourceKind")
}

func (o *insertOpts) build() *analyticsGroupItem.AnalyticsGroupItem {
	return analyticsGroupItem.NewAnalyticsGroupItem(
		analyticsGroupItem.WithGroupId(o.groupId),
		analyticsGroupItem.WithResourceId(o.resourceId),
		analyticsGroupItem.WithResourceKind(o.resourceKind),
		analyticsGroupItem.WithOBOCO(o.oboco),
		analyticsGroupItem.WithOutput(o.output),
	).(*analyticsGroupItem.AnalyticsGroupItem)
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
				c, opts.yes, fmt.Sprintf(insertConfirm, opts.resourceId, opts.groupId),
			)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().Insert(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
