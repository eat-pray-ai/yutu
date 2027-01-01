// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroupItem

import (
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/spf13/cobra"
)

const (
	short             = "Manage YouTube Analytics group items"
	long              = "Manage YouTube Analytics group items. Use this tool to list, add, and remove items in Analytics groups."
	groupIdUsage      = "Unique ID of the analytics group"
	resourceIdUsage   = "ID of the YouTube channel, video, playlist, or asset to add to the group"
	resourceKindUsage = "Type of resource being added (youtube#channel|youtube#playlist|youtube#video|youtubePartner#asset)"
)

var analyticsGroupItemCmd = &cobra.Command{
	Use:   "analyticsGroupItem",
	Short: short,
	Long:  long,
	Run: func(c *cobra.Command, _ []string) {
		_ = c.Help()
	},
}

func init() {
	cmd.RootCmd.AddCommand(analyticsGroupItemCmd)
}
