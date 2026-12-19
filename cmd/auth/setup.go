// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/spf13/cobra"
)

const (
	setupShort   = "Set up GCP project, YouTube APIs, and OAuth client credentials"
	setupLong    = "Configure a GCP project, enable YouTube Data API v3, and save encrypted client_secret.json. Uses gcloud CLI when available, or walks you through the Google Cloud Console."
	setupExample = `  # Run interactive setup wizard
  yutu auth setup

  # Use a specific GCP project and run OAuth login after setup
  yutu auth setup --project my-youtube-project --login

  # Preview setup steps without making changes
  yutu auth setup --project my-youtube-project --dry-run`

	projectUsage  = "GCP project ID to use"
	setupLoginUse = "Run `yutu auth login` after setup completes"
	dryRunUsage   = "Preview changes without making them"
)

type setupOpts struct {
	project string
	login   bool
	dryRun  bool
}

func (o *setupOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVarP(&o.project, "project", "p", "", projectUsage)
	c.Flags().BoolVarP(&o.login, "login", "l", false, setupLoginUse)
	c.Flags().BoolVar(&o.dryRun, "dry-run", false, dryRunUsage)
}

func newSetupCmd(shared *authOpts) *cobra.Command {
	var opts setupOpts

	c := &cobra.Command{
		Use:     "setup",
		Short:   setupShort,
		Long:    setupLong,
		Example: setupExample,
		RunE: func(c *cobra.Command, _ []string) error {
			return auth.NewY2BService(
				auth.WithContext(c.Context()),
				auth.WithOAuthClient(shared.client, pkg.Root.FS()),
				auth.WithToken(shared.token, pkg.Root.FS()),
				auth.WithIO(c.InOrStdin(), c.OutOrStdout()),
				auth.WithErrOut(c.ErrOrStderr()),
				auth.WithProject(opts.project),
				auth.WithDryRun(opts.dryRun),
				auth.WithForceLogin(opts.login),
			).Setup()
		},
	}

	opts.bindFlags(c)
	return c
}
