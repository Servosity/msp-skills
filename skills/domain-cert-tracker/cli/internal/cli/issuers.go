// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel parent (handfixes.json tracker-novels).
// pp:data-source auto
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"github.com/spf13/cobra"
)

func newNovelIssuersCmd(flags *rootFlags) *cobra.Command {

	cmd := &cobra.Command{
		Use:         "issuers",
		Short:       "Certificate issuers seen in CT for client domains",
		Example:     "  domain-cert-tracker-cli issuers audit --days 7 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelIssuersAuditCmd(flags))
	return cmd
}
