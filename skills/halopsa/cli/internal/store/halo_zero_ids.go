// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// migrateZeroIDKeys gives every cached row whose own id is 0 the key this
// version writes for it. Hand-wired (handfixes.json: halo-zero-ids-and-error-list).
//
// Until 0.2.26 such a row was stored under "0". 0.2.27 and 0.2.28 refused that
// id and used the row's name, so an upgraded cache holds the row twice. The rows
// are re-keyed and not purged because an incremental sync would not fetch an
// unchanged row again.
//
// integration-error is purged: 0.2.26 stored each page of that list as one
// record, so the cache holds none of its rows.
func (s *Store) migrateZeroIDKeys(ctx context.Context, conn *sql.Conn) error {
	if exists, err := tableExists(ctx, conn, "resources"); err != nil || !exists {
		return err
	}
	ftsExists, err := tableExists(ctx, conn, "resources_fts")
	if err != nil {
		return err
	}

	var parentKeyed []string
	for resourceType := range zeroIDParentKeyedResources {
		parentKeyed = append(parentKeyed, "'"+resourceType+"'")
	}
	slices.Sort(parentKeyed)
	// Oldest first, so the newest copy of a row is the one that is kept.
	rows, err := conn.QueryContext(ctx, `SELECT resource_type, id, data FROM resources
		WHERE id = '0' OR resource_type IN (`+strings.Join(parentKeyed, ", ")+`)
		ORDER BY updated_at, rowid`)
	if err != nil {
		return fmt.Errorf("reading rows: %w", err)
	}
	defer rows.Close()
	var moves []parentKeyLegacyRow
	for rows.Next() {
		var row parentKeyLegacyRow
		if err := rows.Scan(&row.resourceType, &row.id, &row.data); err != nil {
			return fmt.Errorf("scanning row: %w", err)
		}
		obj, err := DecodeJSONObject(json.RawMessage(row.data))
		if err != nil {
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
		return fmt.Errorf("reading rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("closing rows: %w", err)
	}

	for _, row := range moves {
		if row.id != "0" {
			// The copy under the name is the newer one. Drop the older copy
			// first, because applyParentKeyLegacyRow keeps the row it finds.
			if err := dropResourceRow(ctx, conn, row.resourceType, row.storageID); err != nil {
				return err
			}
		}
		if err := applyParentKeyLegacyRow(ctx, conn, row, ftsExists); err != nil {
			return err
		}
	}
	return purgeResourceTypes(ctx, conn, "integration-error")
}

// dropResourceRow removes one cached row and its typed copy. The caller rewrites
// the index entry of the same key.
func dropResourceRow(ctx context.Context, conn *sql.Conn, resourceType, id string) error {
	if table, ok := typedListTableByResource[resourceType]; ok {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE id = ?`, table), id); err != nil {
			return fmt.Errorf("deleting typed row %s/%s: %w", table, id, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM resources WHERE resource_type = ? AND id = ?`, resourceType, id); err != nil {
		return fmt.Errorf("deleting row %s/%s: %w", resourceType, id, err)
	}
	return nil
}
