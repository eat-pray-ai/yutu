// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"fmt"
	"io"
	"strings"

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
	deleteTool     = "analyticsGroup-delete"
	deleteIdsUsage = "IDs of the analytics groups to delete"
	deleteConfirm  = "Delete analytics group(s): %s"
	deleteShort    = "Delete YouTube Analytics groups"
	deleteLong     = "Delete YouTube Analytics groups. Use this tool to delete Analytics groups by IDs."
	deleteExample  = `  # Delete an analytics group by ID
  yutu analyticsGroup delete --ids grp123
  # Delete multiple analytics groups
  yutu analyticsGroup delete --ids grp1,grp2`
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
				func(input analyticsGroup.AnalyticsGroup) string {
					return fmt.Sprintf(deleteConfirm, strings.Join(input.Ids, ", "))
				},
				func(input analyticsGroup.AnalyticsGroup, w io.Writer) error {
					return input.Delete(w)
				},
			),
		),
	)
	analyticsGroupCmd.AddCommand(newDeleteCmd())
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

func (o *deleteOpts) build() *analyticsGroup.AnalyticsGroup {
	return analyticsGroup.NewAnalyticsGroup(
		analyticsGroup.WithIds(o.ids),
		analyticsGroup.WithOBOCO(o.oboco),
	).(*analyticsGroup.AnalyticsGroup)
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
