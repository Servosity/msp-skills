// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
// Novel feature: surface stale contacts/deals from local store.

package cli

import (
	"database/sql"
	"fmt"

	"github.com/spf13/cobra"
	"hubspot-pp-cli/internal/cliutil"
)

// filterDescription is the help-text for every novel command that exposes
// HubSpot's bulk-operations --filter grammar. Kept identical across commands
// so operator muscle memory transfers; reading it once means knowing it
// everywhere.
const filterDescription = "HubSpot-style filter: bare 'field' (HAS), '!field' (NOT_HAS), 'field=value' (EQ), 'field~token' (CONTAINS_TOKEN). AND within one --filter, OR across multiple --filter flags."

// pp:data-source local
func newNovelStaleCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "stale",
		Short:       "Find stale contacts or deals (no engagement in N days)",
		Long:        `Surface contacts or deals with no engagement in the last N days. Reads from the local SQLite mirror — run 'hubspot-cli sync' first.`,
		Annotations: map[string]string{"pp:parent-group": "true", "mcp:read-only": "true"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	cmd.AddCommand(newStaleContactsCmd(flags))
	cmd.AddCommand(newStaleDealsCmd(flags))
	return cmd
}

// pp:data-source local
func newStaleContactsCmd(flags *rootFlags) *cobra.Command {
	var days int
	var owner string
	var limit int
	var dbPath string
	var filterFlags []string
	var filterDebug bool

	cmd := &cobra.Command{
		Use:         "contacts",
		Short:       "Contacts with no engagement in N days",
		Annotations: map[string]string{"mcp:read-only": "true"},
		Example: `  hubspot-cli stale contacts --days 30 --owner me
  hubspot-cli stale contacts --days 30 --filter 'lifecyclestage=customer !hubspot_owner_id'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "local"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return nil
			}
			expr, err := cliutil.ParseFilters(filterFlags)
			if err != nil {
				return err
			}
			if filterDebug {
				fmt.Fprint(cmd.ErrOrStderr(), expr.DebugString())
			}
			if dbPath == "" {
				dbPath = defaultDBPath("hubspot-cli")
			}
			db, err := hsOpenStore(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "hubspot-contacts-crm") {
				hintIfStale(cmd, db, "hubspot-contacts-crm", flags.maxAge)
			}
			if err := hsRequireCollected(cmd.Context(), db, "stale contacts", "hubspot-contacts-crm", expr.FieldsReferenced()...); err != nil { // hand-wired (handfixes.json: hubspot-reports-read-only-collected-properties)
				return err
			}
			ownerID, err := resolveOwnerArg(db, owner)
			if err != nil {
				return err
			}

			// --filter runs in memory, so with a filter the SQL returns every
			// candidate (LIMIT -1) and --limit is applied after filtering: a
			// row rejected by --filter must never cost a matching row its slot.
			sqlLimit := limit
			if !expr.IsEmpty() || limit <= 0 {
				sqlLimit = -1
			}
			q := `
SELECT * FROM (
  SELECT id,
    COALESCE(json_extract(data, '$.properties.firstname'), '') || ' ' ||
    COALESCE(json_extract(data, '$.properties.lastname'), '') AS name,
    json_extract(data, '$.properties.email') AS email,
    COALESCE(json_extract(data, '$.properties.hubspot_owner_id'), '') AS owner_id,
    json_extract(data, '$.properties.notes_last_contacted') AS last_contacted,
    CAST(
      (julianday('now') - julianday(COALESCE(
        json_extract(data, '$.properties.notes_last_contacted'),
        json_extract(data, '$.properties.notes_last_updated'),
        json_extract(data, '$.properties.hs_lastmodifieddate'),
        created_at
      ))) AS INTEGER
    ) AS idle_days,
    data AS raw_data
  FROM hubspot_contacts_crm
  WHERE COALESCE(archived, 0) = 0
    AND (? = '' OR owner_id = ?)
)
WHERE idle_days >= ?
ORDER BY idle_days DESC
LIMIT ?`
			rows, err := db.DB().QueryContext(cmd.Context(), q, ownerID, ownerID, days, sqlLimit)
			if err != nil {
				return fmt.Errorf("query: %w", err)
			}
			defer rows.Close()

			type out struct {
				ID            string `json:"id"`
				Name          string `json:"name"`
				Email         string `json:"email"`
				OwnerID       string `json:"owner_id"`
				LastContacted string `json:"last_contacted"`
				IdleDays      int64  `json:"idle_days"`
			}
			items := []out{}
			for rows.Next() {
				var o out
				var lc, em sql.NullString
				var raw sql.NullString
				if err := rows.Scan(&o.ID, &o.Name, &em, &o.OwnerID, &lc, &o.IdleDays, &raw); err != nil {
					return err
				}
				o.Email = nullStr(em)
				o.LastContacted = nullStr(lc)
				if !expr.IsEmpty() {
					row := extractPropertiesRow(raw.String, expr.FieldsReferenced())
					if !expr.Match(row) {
						continue
					}
				}
				items = append(items, o)
				if limit > 0 && len(items) >= limit {
					break
				}
			}
			if err := rows.Err(); err != nil {
				return fmt.Errorf("iterating stale contact rows: %w", err)
			}

			if flags.asJSON {
				return flags.printJSON(cmd, items)
			}
			headers := []string{"id", "name", "email", "owner_id", "idle_days", "last_contacted"}
			tableRows := make([][]string, 0, len(items))
			for _, it := range items {
				tableRows = append(tableRows, []string{
					it.ID, it.Name, it.Email, it.OwnerID, fmt.Sprintf("%d", it.IdleDays), it.LastContacted,
				})
			}
			return flags.printTabular(cmd, headers, tableRows)
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "Minimum idle days")
	cmd.Flags().StringVar(&owner, "owner", "", "Filter by owner id, email, or 'me'")
	cmd.Flags().IntVar(&limit, "limit", 50, "Max rows to return")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().StringSliceVar(&filterFlags, "filter", nil, filterDescription)
	cmd.Flags().BoolVar(&filterDebug, "filter-debug", false, "Print parsed --filter expression to stderr before applying it")
	return cmd
}

// pp:data-source local
func newStaleDealsCmd(flags *rootFlags) *cobra.Command {
	var days int
	var owner string
	var stage string
	var limit int
	var dbPath string
	var filterFlags []string
	var filterDebug bool

	cmd := &cobra.Command{
		Use:         "deals",
		Short:       "Open deals with no engagement in N days",
		Annotations: map[string]string{"mcp:read-only": "true"},
		Example: `  hubspot-cli stale deals --days 21 --owner me
  hubspot-cli stale deals --days 30 --filter 'pipeline=default amount~1000'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "local"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return nil
			}
			expr, err := cliutil.ParseFilters(filterFlags)
			if err != nil {
				return err
			}
			if filterDebug {
				fmt.Fprint(cmd.ErrOrStderr(), expr.DebugString())
			}
			if dbPath == "" {
				dbPath = defaultDBPath("hubspot-cli")
			}
			db, err := hsOpenStore(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w", err)
			}
			defer db.Close()
			if !hintIfUnsynced(cmd, db, "hubspot-deals-crm") {
				hintIfStale(cmd, db, "hubspot-deals-crm", flags.maxAge)
			}
			if err := requireKnownDealStates(cmd.Context(), db, "stale deals", ""); err != nil {
				return err
			}
			if err := hsRequireCollected(cmd.Context(), db, "stale deals", "hubspot-deals-crm", expr.FieldsReferenced()...); err != nil { // hand-wired (handfixes.json: hubspot-reports-read-only-collected-properties)
				return err
			}
			ownerID, err := resolveOwnerArg(db, owner)
			if err != nil {
				return err
			}

			// As in stale contacts: filter first, then --limit.
			sqlLimit := limit
			if !expr.IsEmpty() || limit <= 0 {
				sqlLimit = -1
			}
			q := `
SELECT * FROM (
  SELECT id,
    COALESCE(json_extract(data, '$.properties.dealname'), '') AS name,
    CAST(json_extract(data, '$.properties.amount') AS REAL) AS amount,
    COALESCE(json_extract(data, '$.properties.dealstage'), '') AS stage,
    COALESCE(json_extract(data, '$.properties.hubspot_owner_id'), '') AS owner_id,
    json_extract(data, '$.properties.notes_last_contacted') AS last_contacted,
    CAST(
      (julianday('now') - julianday(COALESCE(
        json_extract(data, '$.properties.notes_last_contacted'),
        json_extract(data, '$.properties.notes_last_updated'),
        json_extract(data, '$.properties.hs_lastmodifieddate'),
        created_at
      ))) AS INTEGER
    ) AS idle_days,
    data AS raw_data
  FROM hubspot_deals_crm
  WHERE COALESCE(archived, 0) = 0
    AND (? = '' OR owner_id = ?)
    AND (? = '' OR COALESCE(json_extract(data, '$.properties.dealstage'), '') = ?)
    AND NOT ` + dealClosedSQL("") + `
)
WHERE idle_days >= ?
ORDER BY idle_days DESC
LIMIT ?`
			rows, err := db.DB().QueryContext(cmd.Context(), q, ownerID, ownerID, stage, stage, days, sqlLimit)
			if err != nil {
				return fmt.Errorf("query: %w", err)
			}
			defer rows.Close()

			type out struct {
				ID            string  `json:"id"`
				Name          string  `json:"name"`
				Amount        float64 `json:"amount"`
				Stage         string  `json:"stage"`
				OwnerID       string  `json:"owner_id"`
				LastContacted string  `json:"last_contacted"`
				IdleDays      int64   `json:"idle_days"`
			}
			items := []out{}
			for rows.Next() {
				var o out
				var amt sql.NullFloat64
				var lc sql.NullString
				var raw sql.NullString
				if err := rows.Scan(&o.ID, &o.Name, &amt, &o.Stage, &o.OwnerID, &lc, &o.IdleDays, &raw); err != nil {
					return err
				}
				o.Amount = nullF(amt)
				o.LastContacted = nullStr(lc)
				if !expr.IsEmpty() {
					row := extractPropertiesRow(raw.String, expr.FieldsReferenced())
					if !expr.Match(row) {
						continue
					}
				}
				items = append(items, o)
				if limit > 0 && len(items) >= limit {
					break
				}
			}
			if err := rows.Err(); err != nil {
				return fmt.Errorf("iterating stale deal rows: %w", err)
			}
			if flags.asJSON {
				return flags.printJSON(cmd, items)
			}
			headers := []string{"id", "name", "amount", "stage", "owner_id", "idle_days", "last_contacted"}
			tableRows := make([][]string, 0, len(items))
			for _, it := range items {
				tableRows = append(tableRows, []string{
					it.ID, it.Name, formatAmount(it.Amount), it.Stage, it.OwnerID,
					fmt.Sprintf("%d", it.IdleDays), it.LastContacted,
				})
			}
			return flags.printTabular(cmd, headers, tableRows)
		},
	}
	cmd.Flags().IntVar(&days, "days", 21, "Minimum idle days")
	cmd.Flags().StringVar(&owner, "owner", "", "Filter by owner id, email, or 'me'")
	cmd.Flags().StringVar(&stage, "stage", "", "Filter by dealstage id")
	cmd.Flags().IntVar(&limit, "limit", 50, "Max rows to return")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().StringSliceVar(&filterFlags, "filter", nil, filterDescription)
	cmd.Flags().BoolVar(&filterDebug, "filter-debug", false, "Print parsed --filter expression to stderr before applying it")
	return cmd
}
