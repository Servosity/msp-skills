// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
)

// migrateZeroIDKeys gives every cached row whose own id is 0 the key this
// version writes for it. Hand-wired (handfixes.json: halo-zero-ids-and-error-list).
//
// Until 0.2.26 such a row was stored under "0". 0.2.27 and 0.2.28 refused that
// id and used the row's name, so an upgraded cache holds the row twice. The rows
// are re-keyed and not purged because an incremental sync would not fetch an
// unchanged row again.
func (s *Store) migrateZeroIDKeys(ctx context.Context, conn *sql.Conn) error {
	if exists, err := tableExists(ctx, conn, "resources"); err != nil || !exists {
		return err
	}
	moves, err := zeroIDMoves(ctx, conn)
	if err != nil {
		return err
	}
	if err := applyZeroIDMoves(ctx, conn, moves); err != nil {
		return err
	}
	ftsExists, err := tableExists(ctx, conn, "resources_fts")
	if err != nil {
		return err
	}
	return dropErrorPageRecord(ctx, conn, ftsExists)
}

func applyZeroIDMoves(ctx context.Context, conn *sql.Conn, moves []parentKeyLegacyRow) error {
	ftsExists, err := tableExists(ctx, conn, "resources_fts")
	if err != nil {
		return err
	}
	for _, row := range moves {
		// The new key can be taken: by an older or newer copy of this row, or by
		// another row whose id equals this row's name.
		var data string
		var stale bool
		err := conn.QueryRowContext(ctx, `SELECT taken.data, coalesce((taken.updated_at, taken.rowid) < (row.updated_at, row.rowid), 0)
			FROM resources AS taken JOIN resources AS row ON row.resource_type = taken.resource_type
			WHERE taken.resource_type = ? AND taken.id = ? AND row.id = ?`,
			row.resourceType, row.storageID, row.id).Scan(&data, &stale)
		if err != nil && err != sql.ErrNoRows {
			return fmt.Errorf("checking row %s/%s: %w", row.resourceType, row.storageID, err)
		}
		if err == nil {
			obj, err := DecodeJSONObject(json.RawMessage(data))
			if err != nil || !ownIDIsZero(row.resourceType, obj) {
				continue
			}
			if stale {
				// applyParentKeyLegacyRow keeps the row it finds under the new key.
				if err := dropResourceRow(ctx, conn, row.resourceType, row.storageID, ftsExists); err != nil {
					return err
				}
			}
		}
		if err := applyParentKeyLegacyRow(ctx, conn, row, ftsExists); err != nil {
			return err
		}
	}
	return nil
}

// zeroIDMoves lists the rows with an own id of 0 that are stored under another
// key than the current one, oldest first.
func zeroIDMoves(ctx context.Context, conn *sql.Conn) ([]parentKeyLegacyRow, error) {
	var types []string
	for resourceType := range zeroIDParentKeyedResources {
		types = append(types, resourceType)
	}
	slices.Sort(types)
	parentKeyed, err := json.Marshal(types)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, `SELECT resource_type, id, data FROM resources
		WHERE id = '0' OR resource_type IN (SELECT value FROM json_each(?))
		ORDER BY updated_at, rowid`, string(parentKeyed))
	if err != nil {
		return nil, fmt.Errorf("reading rows: %w", err)
	}
	defer rows.Close()
	var moves []parentKeyLegacyRow
	for rows.Next() {
		var row parentKeyLegacyRow
		if err := rows.Scan(&row.resourceType, &row.id, &row.data); err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		// Schema 16 moves event keys together, including descriptive
		// aliases that might occupy another event's destination.
		if isTimesheetEvent(row.resourceType) {
			continue
		}
		obj, err := DecodeJSONObject(json.RawMessage(row.data))
		if err != nil || !ownIDIsZero(row.resourceType, obj) {
			continue
		}
		id := ExtractResourceID(row.resourceType, obj)
		if id == "" || (id != "0" && row.id != "0") {
			continue
		}
		row.storageID = resourceStorageID(row.resourceType, id, obj)
		if row.storageID != row.id {
			moves = append(moves, row)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading rows: %w", err)
	}
	return moves, nil
}

// dropErrorPageRecord removes the record that 0.2.26 made of a whole page of
// integration errors, and the sync state that called it complete. Rows cached
// one at a time stay.
func dropErrorPageRecord(ctx context.Context, conn *sql.Conn, ftsExists bool) error {
	const resource = "integration-error"
	var data string
	err := conn.QueryRowContext(ctx, `SELECT data FROM resources WHERE resource_type = ? AND id = ?`, resource, resource).Scan(&data)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the stored page of %s: %w", resource, err)
	}
	if err := dropResourceRow(ctx, conn, resource, resource, ftsExists); err != nil {
		return err
	}
	exists, err := tableExists(ctx, conn, "sync_state")
	if err != nil || !exists {
		return err
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM sync_state WHERE resource_type = ?`, resource); err != nil {
		return fmt.Errorf("clearing the sync state of %s: %w", resource, err)
	}
	return nil
}

// dropResourceRow removes one cached row, its typed copy and its index entry.
func dropResourceRow(ctx context.Context, conn *sql.Conn, resourceType, id string, ftsExists bool) error {
	if table, ok := typedListTableByResource[resourceType]; ok {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE id = ?`, table), id); err != nil {
			return fmt.Errorf("deleting typed row %s/%s: %w", table, id, err)
		}
	}
	if ftsExists {
		if _, err := conn.ExecContext(ctx, `DELETE FROM resources_fts WHERE rowid = ?`, ftsRowID(resourceType, id)); err != nil {
			return fmt.Errorf("deleting index entry %s/%s: %w", resourceType, id, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, id); err != nil {
		return fmt.Errorf("deleting row %s/%s: %w", resourceType, id, err)
	}
	return nil
}
