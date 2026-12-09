// Copyright 2025 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"log/slog"
	"os"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/spf13/cobra"
)

const (
	authShort    = "Authenticate with YouTube APIs"
	authLong     = "Authenticate with YouTube APIs to access and manage YouTube resources."
	credUsage    = "Path to client secret file, or Base64 encoded string, or JSON string (env: YUTU_CREDENTIAL)"
	tokenUsage   = "Path to token file, Base64, JSON, or access token (env: YUTU_TOKEN)"
	browserUsage = "Open browser automatically"
)

func init() {
	RootCmd.AddCommand(newAuthCmd())
}

type authOpts struct {
	credential string
	token      string
	browser    bool
}

func (o *authOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVarP(
		&o.credential, "credential", "c", auth.DefaultCredentialFile, credUsage,
	)
	c.Flags().StringVarP(
		&o.token, "token", "t", auth.DefaultTokenFile, tokenUsage,
	)
	c.Flags().BoolVarP(&o.browser, "browser", "b", true, browserUsage)
}

func newAuthCmd() *cobra.Command {
	var opts authOpts

	c := &cobra.Command{
		Use:   "auth",
		Short: authShort,
		Long:  authLong,
		PreRunE: func(c *cobra.Command, _ []string) (errs error) {
			var err error
			opts.credential, err = utils.ResolveCredential(c, "credential", "YUTU_CREDENTIAL", opts.credential)
			errs = errors.Join(errs, err)
			opts.token, err = utils.ResolveCredential(c, "token", "YUTU_TOKEN", opts.token)
			errs = errors.Join(errs, err)
			return errs
		},
		Run: func(c *cobra.Command, _ []string) {
			if _, err := auth.NewY2BService(
				auth.WithContext(c.Context()),
				auth.WithCredential(opts.credential, pkg.Root.FS()),
				auth.WithToken(opts.token, pkg.Root.FS()),
				auth.WithRedirectURL(common.DefaultRedirectURL),
				auth.WithBrowser(opts.browser),
				auth.WithSaveCredential(true),
			).GetService(); err != nil {
				slog.Error("authentication failed", "error", err)
				os.Exit(1)
			}
		},
	}

	opts.bindFlags(c)
	return c
}
