// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"encoding/json/jsontext"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analyticsGroupItem"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	listTool    = "analyticsGroupItem-list"
	listShort   = "List YouTube Analytics group items"
	listLong    = "List YouTube Analytics group items. Use this tool to retrieve items belonging to an Analytics group."
	listExample = `  # List items in an Analytics group
  yutu analyticsGroupItem list --groupId grp123
  # List items in JSON format
  yutu analyticsGroupItem list --groupId grp123 --output json`
)

var listInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"group_id"},
	Properties: map[string]*jsonschema.Schema{
		"group_id": {Type: "string", Description: groupIdUsage},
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
			listTool, func(input analyticsGroupItem.AnalyticsGroupItem, writer io.Writer) error {
				return input.List(writer)
			},
		),
	)
	analyticsGroupItemCmd.AddCommand(newListCmd())
}

type listOpts struct {
	groupId    string
	maxResults int64
	oboco      string
	output     string
}

func (o *listOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVar(&o.groupId, "groupId", "", groupIdUsage)
	c.Flags().Int64VarP(&o.maxResults, "maxResults", "n", 0, pkg.MRUsage)
	c.Flags().StringVarP(&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage)
	c.Flags().StringVarP(&o.output, "output", "o", "table", pkg.TableUsage)
	_ = c.MarkFlagRequired("groupId")
}

func (o *listOpts) build() *analyticsGroupItem.AnalyticsGroupItem {
	return analyticsGroupItem.NewAnalyticsGroupItem(
		analyticsGroupItem.WithGroupId(o.groupId),
		analyticsGroupItem.WithMaxResults(o.maxResults),
		analyticsGroupItem.WithOBOCO(o.oboco),
		analyticsGroupItem.WithOutput(o.output),
	).(*analyticsGroupItem.AnalyticsGroupItem)
}

func newListCmd() *cobra.Command {
	var opts listOpts

	c := &cobra.Command{
		Use:     "list",
		Short:   listShort,
		Long:    listLong,
		Example: listExample,
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().List(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
