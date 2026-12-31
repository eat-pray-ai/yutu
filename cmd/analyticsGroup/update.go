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
	updateTool    = "analyticsGroup-update"
	updateIdUsage = "ID of the analytics group to update"
	updateConfirm = "Update analytics group: %s"
	updateShort   = "Update a YouTube Analytics group"
	updateLong    = "Update a YouTube Analytics group. Use this tool to rename an existing Analytics group."
	updateExample = `  # Rename an analytics group
  yutu analyticsGroup update --id grp123 --title 'Updated Series'`
)

var updateInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"ids", "title"},
	Properties: map[string]*jsonschema.Schema{
		"ids": {
			Type: "array", Description: updateIdUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"title":                      {Type: "string", Description: titleUsage},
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
			Name: updateTool, Title: updateShort, Description: updateLong,
			InputSchema: updateInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    false,
			},
		}, cobramcp.GenToolHandlerWithMRTR(
			updateTool, cobramcp.ConfirmThen(
				func(input analyticsGroup.AnalyticsGroup) string {
					id := ""
					if len(input.Ids) > 0 {
						id = input.Ids[0]
					}
					return fmt.Sprintf(updateConfirm, id)
				},
				func(input analyticsGroup.AnalyticsGroup, w io.Writer) error {
					return input.Update(w)
				},
			),
		),
	)
	analyticsGroupCmd.AddCommand(newUpdateCmd())
}

type updateOpts struct {
	id     string
	title  string
	oboco  string
	output string
	yes    bool
}

func (o *updateOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVarP(&o.id, "id", "i", "", updateIdUsage)
	c.Flags().StringVarP(&o.title, "title", "t", "", titleUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().StringVarP(&o.output, "output", "o", "", pkg.SilentUsage)
	c.Flags().BoolVar(&o.yes, "yes", false, pkg.ConfirmedUsage)
	_ = c.MarkFlagRequired("id")
	_ = c.MarkFlagRequired("title")
}

func (o *updateOpts) build() *analyticsGroup.AnalyticsGroup {
	return analyticsGroup.NewAnalyticsGroup(
		analyticsGroup.WithIds([]string{o.id}),
		analyticsGroup.WithTitle(o.title),
		analyticsGroup.WithOBOCO(o.oboco),
		analyticsGroup.WithOutput(o.output),
	).(*analyticsGroup.AnalyticsGroup)
}

func newUpdateCmd() *cobra.Command {
	var opts updateOpts

	c := &cobra.Command{
		Use:     "update",
		Short:   updateShort,
		Long:    updateLong,
		Example: updateExample,
		PreRunE: func(c *cobra.Command, _ []string) error {
			return utils.ConfirmPreRun(
				c, opts.yes, fmt.Sprintf(updateConfirm, opts.id),
			)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().Update(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
