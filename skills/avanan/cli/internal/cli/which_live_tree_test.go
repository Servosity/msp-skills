// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"github.com/spf13/cobra"
	"testing"
)

func TestWhichRanksUnindexedCommand(t *testing.T) {
	root := &cobra.Command{Use: "example"}
	commands := &cobra.Command{Use: "reports"}
	commands.AddCommand(&cobra.Command{Use: "daily", Aliases: []string{"today"}, Short: "Daily reports", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(commands)
	for _, query := range []string{"reports daily", "reports today"} {
		got := rankWhich(whichCommandIndex(root), query, 1)
		if len(got) != 1 || got[0].Entry.Command != "reports daily" {
			t.Fatalf("query %q returned %#v", query, got)
		}
	}
}
