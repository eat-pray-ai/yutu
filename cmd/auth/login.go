// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"fmt"
	"strings"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/spf13/cobra"
)

const (
	loginShort   = "Log in with OAuth 2.0 and save encrypted client secret and token"
	loginLong    = "Run a fresh OAuth 2.0 login flow with optional scope selection and save encrypted client secret and token."
	loginExample = `  # Log in with default YouTube scopes
  yutu auth login

  # Log in with read-only YouTube scope
  yutu auth login --scopes Readonly

  # Log in with custom scopes
  yutu auth login --scopes Youtube,Upload`
	browserUsage = "Open browser automatically"
)

var scopesUsage = "Comma-separated OAuth scopes (" + strings.Join(auth.ScopeNames, ", ") + ")"

type loginOpts struct {
	browser bool
	scopes  []string
}

func (o *loginOpts) bindFlags(c *cobra.Command) {
	c.Flags().BoolVarP(&o.browser, "browser", "b", true, browserUsage)
	c.Flags().StringSliceVarP(&o.scopes, "scopes", "s", auth.DefaultScopeNames, scopesUsage)
}

func newLoginCmd(shared *authOpts) *cobra.Command {
	var opts loginOpts

	c := &cobra.Command{
		Use:     "login",
		Short:   loginShort,
		Long:    loginLong,
		Example: loginExample,
		RunE: func(c *cobra.Command, _ []string) error {
			scopes, err := auth.ResolveScopes(opts.scopes)
			if err != nil {
				return err
			}
			if _, err := auth.NewY2BService(
				auth.WithContext(c.Context()),
				auth.WithCredential(shared.credential, pkg.Root.FS()),
				auth.WithToken(shared.token, pkg.Root.FS()),
				auth.WithBrowser(opts.browser),
				auth.WithIO(c.InOrStdin(), c.OutOrStdout()),
				auth.WithScopes(scopes),
				auth.WithForceLogin(true),
				auth.WithSaveCredential(true),
			).GetService(); err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "Authenticated successfully.")
			return err
		},
	}

	opts.bindFlags(c)
	return c
}
