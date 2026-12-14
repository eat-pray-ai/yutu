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
	credential string
	token      string
}

func (o *authOpts) bindFlags(c *cobra.Command) {
	c.PersistentFlags().StringVarP(
		&o.credential, "credential", "c", auth.DefaultCredentialFile, auth.CredUsage,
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
			var credErr, tokErr error
			opts.credential, credErr = utils.ResolveCredential(
				c, "credential", "YUTU_CREDENTIAL", opts.credential,
			)
			opts.token, tokErr = utils.ResolveCredential(
				c, "token", "YUTU_TOKEN", opts.token,
			)
			return errors.Join(credErr, tokErr)
		},
		Run: func(c *cobra.Command, _ []string) {
			_ = c.Help()
		},
	}

	opts.bindFlags(c)
	c.AddCommand(
		newLoginCmd(&opts),
		newStatusCmd(&opts),
		newLogoutCmd(&opts),
	)
	return c
}
