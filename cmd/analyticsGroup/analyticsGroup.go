// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/spf13/cobra"
)

const (
	short         = "Manage YouTube Analytics groups"
	long          = "Manage YouTube Analytics groups. Use this tool to list, create, update, and delete Analytics groups."
	mineUsage     = "Return groups owned by the authenticated user"
	titleUsage    = "Title of the analytics group"
	itemTypeUsage = "Type of resources in the group (youtube#channel|youtube#playlist|youtube#video|youtubePartner#asset)"
)

var analyticsGroupCmd = &cobra.Command{
	Use:   "analyticsGroup",
	Short: short,
	Long:  long,
	Run: func(c *cobra.Command, _ []string) {
		_ = c.Help()
	},
}

func init() {
	cmd.RootCmd.AddCommand(analyticsGroupCmd)
}
