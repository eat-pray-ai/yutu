// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const (
	short = "CLI, MCP server, and AI Agent to automate YouTube workflows"
	long  = `yutu is a CLI, MCP server, and AI Agent that automates your YouTube workflows from the terminal or any AI Agent.

Environment variables:
  YUTU_CREDENTIAL    Path/Base64/JSON of OAuth client secret (default: ~/.config/yutu/client_secret.json)
  YUTU_CACHE_TOKEN   Path/Base64/JSON/access token of OAuth token (default: ~/.config/yutu/youtube.token.json)
  YUTU_ROOT          Root directory for file resolution (default: current working directory)
  YUTU_LOG_LEVEL     Log level: DEBUG, INFO, WARN, ERROR (default: INFO)`
)

var RootCmd = &cobra.Command{
	Use:          "yutu",
	Short:        short,
	Long:         long,
	SilenceUsage: true,

	Run: func(c *cobra.Command, _ []string) {
		_ = c.Help()
	},
}

func Execute() {
	cmd, err := RootCmd.ExecuteC()
	if err != nil {
		if cmd == nil {
			cmd = RootCmd
		}
		_, _ = fmt.Fprintf(
			cmd.ErrOrStderr(), "Run '%s -h' to see usage.\n", cmd.CommandPath(),
		)
		os.Exit(1)
	}
}
