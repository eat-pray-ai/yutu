// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/auth"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/spf13/cobra"
)

const (
	statusShort   = "Show current authentication status"
	statusLong    = "Inspect configured client secret, token, and granted scopes."
	statusExample = `  # Show authentication status
  yutu auth status

  # Output authentication status as JSON
  yutu auth status --output json`
)

type statusOpts struct {
	output string
}

func (o *statusOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVarP(&o.output, "output", "o", "table", pkg.TableUsage)
}

func newStatusCmd(shared *authOpts) *cobra.Command {
	var opts statusOpts

	c := &cobra.Command{
		Use:     "status",
		Short:   statusShort,
		Long:    statusLong,
		Example: statusExample,
		RunE: func(c *cobra.Command, _ []string) error {
			st, err := auth.NewY2BService(
				auth.WithContext(c.Context()),
				auth.WithCredential(shared.credential, pkg.Root.FS()),
				auth.WithToken(shared.token, pkg.Root.FS()),
			).Status()
			if err != nil {
				return err
			}
			return printAuthStatus(opts.output, st, c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}

func printAuthStatus(output string, st *auth.Status, w io.Writer) error {
	switch output {
	case "json":
		return utils.PrintJSON(st, w)
	case "yaml":
		return utils.PrintYAML(st, w)
	case "table":
		tb := table.NewWriter()
		tb.SetStyle(pkg.TableStyle)
		tb.AppendHeader(table.Row{"Field", "Value"})
		tb.AppendRow(table.Row{"Status", st.Status})
		if st.ClientID != "" {
			tb.AppendRow(table.Row{"Client ID", st.ClientID})
		}
		cred := st.Credential
		if st.CredentialEncrypted {
			cred += " (encrypted)"
		}
		tb.AppendRow(table.Row{"Credential", cred})
		if st.CredentialError != "" {
			tb.AppendRow(table.Row{"Credential Error", st.CredentialError})
		}
		tok := st.Token
		if st.TokenEncrypted {
			tok += " (encrypted)"
		}
		tb.AppendRow(table.Row{"Token", tok})
		if st.TokenError != "" {
			tb.AppendRow(table.Row{"Token Error", st.TokenError})
		}
		if st.Expiry != nil {
			tb.AppendRow(table.Row{"Expiry", st.Expiry.Format(time.RFC3339)})
		}
		if len(st.Scopes) > 0 {
			tb.AppendRow(table.Row{"Scopes", strings.Join(st.Scopes, ", ")})
		}
		_, err := fmt.Fprintln(w, tb.Render())
		return err
	default:
		return fmt.Errorf("unsupported output format %q: choose table, json, or yaml", output)
	}
}
