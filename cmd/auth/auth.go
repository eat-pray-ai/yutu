// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"errors"

	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/spf13/cobra"
)

const (
	short = "Authenticate with YouTube APIs"
	long  = "Authenticate with YouTube APIs to access and manage YouTube resources."
)

type authOpts struct {
	client string
	token  string
}

func (o *authOpts) bindFlags(c *cobra.Command) {
	c.PersistentFlags().StringVarP(
		&o.client, "client", "c", auth.DefaultClientFile, auth.ClientUsage,
	)
	c.PersistentFlags().StringVarP(
		&o.token, "token", "t", auth.DefaultTokenFile, auth.TokenUsage,
	)
}

func init() {
	cmd.RootCmd.AddCommand(newAuthCmd())
}

func newAuthCmd() *cobra.Command {
	var opts authOpts

	c := &cobra.Command{
		Use:   "auth",
		Short: short,
		Long:  long,
		PersistentPreRunE: func(c *cobra.Command, _ []string) error {
			if c.Name() == "auth" {
				return nil
			}
			var clientErr, tokErr error
			opts.client, clientErr = utils.ResolveCredential(
				c, "client", "YUTU_CLIENT", opts.client,
			)
			opts.token, tokErr = utils.ResolveCredential(
				c, "token", "YUTU_TOKEN", opts.token,
			)
			return errors.Join(clientErr, tokErr)
		},
		Run: func(c *cobra.Command, _ []string) {
			_ = c.Help()
		},
	}

	opts.bindFlags(c)
	c.AddCommand(
		newSetupCmd(&opts),
		newLoginCmd(&opts),
		newStatusCmd(&opts),
		newLogoutCmd(&opts),
	)
	return c
}
