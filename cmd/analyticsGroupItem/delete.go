// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"fmt"
	"io"
	"strings"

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
	deleteTool     = "analyticsGroupItem-delete"
	deleteIdsUsage = "IDs of the analytics group items to remove"
	deleteConfirm  = "Delete analytics group item(s): %s"
	deleteShort    = "Remove items from a YouTube Analytics group"
	deleteLong     = "Remove items from a YouTube Analytics group. Use this tool to remove Analytics group items by IDs."
	deleteExample  = `  # Remove an item from an Analytics group
  yutu analyticsGroupItem delete --ids item123
  # Remove multiple items from an Analytics group
  yutu analyticsGroupItem delete --ids item1,item2`
)

var deleteInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"ids"},
	Properties: map[string]*jsonschema.Schema{
		"ids": {
			Type: "array", Description: deleteIdsUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"on_behalf_of_content_owner": {Type: "string", Description: pkg.OBOCOUsage},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: deleteTool, Title: deleteShort, Description: deleteLong,
			InputSchema: deleteInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    false,
			},
		}, cobramcp.GenToolHandlerWithMRTR(
			deleteTool, cobramcp.ConfirmThen(
				func(input analyticsGroupItem.AnalyticsGroupItem) string {
					return fmt.Sprintf(deleteConfirm, strings.Join(input.Ids, ", "))
				},
				func(input analyticsGroupItem.AnalyticsGroupItem, w io.Writer) error {
					return input.Delete(w)
				},
			),
		),
	)
	analyticsGroupItemCmd.AddCommand(newDeleteCmd())
}

type deleteOpts struct {
	ids   []string
	oboco string
	yes   bool
}

func (o *deleteOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringSliceVarP(&o.ids, "ids", "i", nil, deleteIdsUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().BoolVar(&o.yes, "yes", false, pkg.ConfirmedUsage)
	_ = c.MarkFlagRequired("ids")
}

func (o *deleteOpts) build() *analyticsGroupItem.AnalyticsGroupItem {
	return analyticsGroupItem.NewAnalyticsGroupItem(
		analyticsGroupItem.WithIds(o.ids),
		analyticsGroupItem.WithOBOCO(o.oboco),
	).(*analyticsGroupItem.AnalyticsGroupItem)
}

func newDeleteCmd() *cobra.Command {
	var opts deleteOpts

	c := &cobra.Command{
		Use:     "delete",
		Short:   deleteShort,
		Long:    deleteLong,
		Example: deleteExample,
		PreRunE: func(c *cobra.Command, _ []string) error {
			return utils.ConfirmPreRun(
				c, opts.yes, fmt.Sprintf(deleteConfirm, strings.Join(opts.ids, ", ")),
			)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().Delete(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
