// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"encoding/json/jsontext"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analyticsGroup"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	listTool     = "analyticsGroup-list"
	listIdsUsage = "Comma-separated list of analytics group IDs to retrieve"
	listShort    = "List YouTube Analytics groups"
	listLong     = "List YouTube Analytics groups. Use this tool to retrieve Analytics groups owned by the authenticated user or by IDs."
	listExample  = `  # List your Analytics groups
  yutu analyticsGroup list --mine
  # List specific Analytics groups by ID in JSON format
  yutu analyticsGroup list --ids grp1,grp2 --output json`
)

var listInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{},
	Properties: map[string]*jsonschema.Schema{
		"ids": {
			Type: "array", Description: listIdsUsage,
			Items: &jsonschema.Schema{Type: "string"},
		},
		"mine": {Type: "boolean", Description: mineUsage},
		"max_results": {
			Type: "number", Description: pkg.MRUsage,
			Default: jsontext.Value("0"),
			Minimum: new(float64(0)),
		},
		"on_behalf_of_content_owner": {Type: "string", Description: pkg.OBOCOUsage},
		"output": {
			Type: "string", Enum: []any{"json", "yaml", "table"},
			Description: pkg.TableUsage, Default: jsontext.Value(`"json"`),
		},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: listTool, Title: listShort, Description: listLong,
			InputSchema: listInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    true,
			},
		}, cobramcp.GenToolHandler(
			listTool, func(input analyticsGroup.AnalyticsGroup, writer io.Writer) error {
				return input.List(writer)
			},
		),
	)
	analyticsGroupCmd.AddCommand(newListCmd())
}

type listOpts struct {
	ids        []string
	mine       bool
	maxResults int64
	oboco      string
	output     string
}

func (o *listOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringSliceVarP(&o.ids, "ids", "i", nil, listIdsUsage)
	c.Flags().BoolVarP(&o.mine, "mine", "m", false, mineUsage)
	c.Flags().Int64VarP(&o.maxResults, "maxResults", "n", 0, pkg.MRUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().StringVarP(&o.output, "output", "o", "table", pkg.TableUsage)
}

func (o *listOpts) build(f *pflag.FlagSet) *analyticsGroup.AnalyticsGroup {
	return analyticsGroup.NewAnalyticsGroup(
		analyticsGroup.WithIds(o.ids),
		utils.OptIfChanged(f, "mine", &o.mine, analyticsGroup.WithMine),
		analyticsGroup.WithMaxResults(o.maxResults),
		analyticsGroup.WithOBOCO(o.oboco),
		analyticsGroup.WithOutput(o.output),
	).(*analyticsGroup.AnalyticsGroup)
}

func newListCmd() *cobra.Command {
	var opts listOpts

	c := &cobra.Command{
		Use:     "list",
		Short:   listShort,
		Long:    listLong,
		Example: listExample,
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build(c.Flags()).List(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
