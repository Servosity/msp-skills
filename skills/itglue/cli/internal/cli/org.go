// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

// newNovelOrgCmd groups organization-level offline views built from the local
// store. Distinct from `organizations` (the live API resource commands): `org`
// children read the synced SQLite mirror and make zero API calls.
func newNovelOrgCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "org",
		Short:       "Work with org",
		Example:     "  itglue-cli org show 12345 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelOrgShowCmd(flags))
	return cmd
}
