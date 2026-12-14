// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/spf13/cobra"
)

const (
	logoutShort   = "Revoke token and delete stored token file"
	logoutLong    = "Revoke the current OAuth token and delete stored token files."
	logoutExample = `  # Log out with interactive confirmation
  yutu auth logout

  # Log out without confirmation prompt
  yutu auth logout --yes`
	logoutConfirm = "Revoke OAuth token and delete stored token files?"
)

type logoutOpts struct {
	yes bool
}

func (o *logoutOpts) bindFlags(c *cobra.Command) {
	c.Flags().BoolVarP(&o.yes, "yes", "y", false, pkg.ConfirmedUsage)
}

func newLogoutCmd(shared *authOpts) *cobra.Command {
	var opts logoutOpts

	c := &cobra.Command{
		Use:     "logout",
		Short:   logoutShort,
		Long:    logoutLong,
		Example: logoutExample,
		PreRunE: func(c *cobra.Command, _ []string) error {
			return utils.ConfirmPreRun(c, opts.yes, logoutConfirm)
		},
		RunE: func(c *cobra.Command, _ []string) error {
			return auth.NewY2BService(
				auth.WithContext(c.Context()),
				auth.WithToken(shared.token, pkg.Root.FS()),
				auth.WithIO(c.InOrStdin(), c.OutOrStdout()),
			).Logout()
		},
	}

	opts.bindFlags(c)
	return c
}
