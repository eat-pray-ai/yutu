// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analyticsGroup

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestListOpts_Build(t *testing.T) {
	t.Run("omitted mine flag remains nil", func(t *testing.T) {
		var opts listOpts
		c := &cobra.Command{}
		opts.bindFlags(c)
		if err := c.ParseFlags([]string{"--ids", "g1,g2"}); err != nil {
			t.Fatalf("ParseFlags() error = %v", err)
		}

		got := opts.build(c.Flags())
		if got.Mine != nil {
			t.Errorf("Mine = %v, want nil", *got.Mine)
		}
		if len(got.Ids) != 2 {
			t.Errorf("Ids = %v, want 2 elements", got.Ids)
		}
	})

	t.Run("explicit mine flag sets pointer", func(t *testing.T) {
		var opts listOpts
		c := &cobra.Command{}
		opts.bindFlags(c)
		if err := c.ParseFlags([]string{"--mine"}); err != nil {
			t.Fatalf("ParseFlags() error = %v", err)
		}

		got := opts.build(c.Flags())
		if got.Mine == nil || !*got.Mine {
			t.Errorf("Mine = %v, want true", got.Mine)
		}
	})
}
