// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"sort"
	"time"

	"acronis-pp-cli/internal/cliutil"
	"acronis-pp-cli/internal/store"
	"github.com/spf13/cobra"
)

type staleAgentRow struct {
	TenantID   string `json:"tenant_id"`
	TenantName string `json:"tenant_name"`
	AgentID    string `json:"agent_id"`
	Hostname   string `json:"hostname"`
	LastSeen   string `json:"last_seen"`
	Status     string `json:"status"`
	Version    string `json:"version"`
}

// computeStaleAgents returns agents whose last_seen is older than the cutoff
// (now - olderThan), or whose status does not prove they are online (offline or
// unknown). The Agent API reports only whether an agent is online now, not when
// it last checked in, so an online agent with no last_seen is not stale. An
// unrecognized last_seen value fails the report instead of hiding the agent.
func computeStaleAgents(db *store.Store, olderThan time.Duration, now time.Time) ([]staleAgentRow, error) {
	names, err := tenantNames(db)
	if err != nil {
		return nil, err
	}
	cutoff := now.Add(-olderThan)

	rows, err := db.Query(`SELECT id, tenant_id, hostname, last_seen, status, version FROM ` + acronisAgents)
	if err != nil {
		return nil, fmt.Errorf("querying agent_manager: %w", err)
	}
	defer rows.Close()

	var out []staleAgentRow
	for rows.Next() {
		var id string
		var tenantID, hostname, lastSeen, status, version *string
		if err := rows.Scan(&id, &tenantID, &hostname, &lastSeen, &status, &version); err != nil {
			return nil, fmt.Errorf("reading agent_manager: %w", err)
		}
		ls := deref(lastSeen)
		seen, known, err := rollupTime(ls)
		if err != nil {
			return nil, fmt.Errorf("agent %s: %w", id, err)
		}
		stale := known && seen.Before(cutoff)
		if agentNotOnline(deref(status)) {
			stale = true
		}
		if !stale {
			continue
		}
		tid := deref(tenantID)
		out = append(out, staleAgentRow{
			TenantID:   tid,
			TenantName: names[tid],
			AgentID:    id,
			Hostname:   deref(hostname),
			LastSeen:   ls,
			Status:     deref(status),
			Version:    deref(version),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading agent_manager: %w", err)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TenantID != out[j].TenantID {
			return out[i].TenantID < out[j].TenantID
		}
		return out[i].LastSeen < out[j].LastSeen
	})
	return out, nil
}

// pp:data-source local
func newNovelAgentsStaleCmd(flags *rootFlags) *cobra.Command {
	var flagOlderThan string
	var dbPath string
	var limit int

	cmd := &cobra.Command{
		Use:         "stale",
		Short:       "List backup agents that are offline, or that were last seen before a threshold, across every tenant, sorted by customer.",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			olderThan := 7 * 24 * time.Hour
			if flagOlderThan != "" {
				d, err := cliutil.ParseDurationLoose(flagOlderThan)
				if err != nil {
					return fmt.Errorf("invalid --older-than %q: %w", flagOlderThan, err)
				}
				olderThan = d
			}

			if err := validateDataSourceStrategy(flags, "local"); err != nil {
				return err
			}
			db, err := openNovelDB(cmd, dbPath, "agent-manager")
			if err != nil {
				return err
			}
			defer db.Close()
			maybeEmitSyncHints(cmd, db, "", flags.maxAge)

			rowsOut, err := computeStaleAgents(db, olderThan, time.Now())
			if err != nil {
				return err
			}
			if limit > 0 && len(rowsOut) > limit {
				rowsOut = rowsOut[:limit]
			}

			if wantJSON(flags, cmd) {
				if rowsOut == nil {
					rowsOut = []staleAgentRow{}
				}
				return encodeJSON(cmd, flags, rowsOut)
			}
			if len(rowsOut) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No stale agents — run 'acronis-cli sync' first if you expected data.")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-24s %-20s %-20s %-24s %s\n", "TENANT", "AGENT_ID", "HOSTNAME", "LAST_SEEN", "VERSION")
			for _, r := range rowsOut {
				label := r.TenantName
				if label == "" {
					label = r.TenantID
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-24s %-20s %-20s %-24s %s\n", truncate(label, 24), truncate(r.AgentID, 20), truncate(r.Hostname, 20), r.LastSeen, cliutil.ScrubTerminal(r.Version))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagOlderThan, "older-than", "7d", "Also flag an online agent last seen before this window (e.g. 7d, 72h), when Acronis reports a last-seen time")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path (default: ~/.local/share/acronis-cli/data.db)")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum agents to show (0 = all)")
	return cmd
}
