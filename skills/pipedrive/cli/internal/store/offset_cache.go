// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package store

import (
	"fmt"
	"time"
)

// Deletions invalidate a saved offset even if older rows still populate the
// cache or new IDs have replaced the deleted rows. Keep one counter per type.
const offsetCacheTable = `CREATE TABLE IF NOT EXISTS pipedrive_cache_removals (
	resource_type TEXT PRIMARY KEY, removals INTEGER NOT NULL
)`

const incrementCacheRemovals = ` BEGIN
	INSERT INTO pipedrive_cache_removals(resource_type, removals) VALUES(OLD.resource_type, 1)
	ON CONFLICT(resource_type) DO UPDATE SET removals = removals + 1;
END`

const offsetCacheDeleteTrigger = `CREATE TRIGGER IF NOT EXISTS pipedrive_cache_delete
	AFTER DELETE ON resources` + incrementCacheRemovals

const offsetCacheKeyTrigger = `CREATE TRIGGER IF NOT EXISTS pipedrive_cache_key_change
	AFTER UPDATE OF resource_type, id ON resources
	WHEN OLD.resource_type != NEW.resource_type OR OLD.id != NEW.id` + incrementCacheRemovals

const cacheRemovalsSQL = `SELECT COALESCE((SELECT removals FROM pipedrive_cache_removals WHERE resource_type = ?), 0)`

func (s *Store) CacheRemovals(resource string) (int64, error) {
	var removals int64
	err := s.db.QueryRow(cacheRemovalsSQL, resource).Scan(&removals)
	return removals, err
}

// Check in the same write that certifies completion. A deletion during the
// fetch leaves the previous window available for a rewind on the next run.
func (s *Store) CompleteOffsetWalk(resource, scope string, count int, watermark time.Time, expectedRemovals int64) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	result, err := s.db.Exec(`UPDATE sync_state SET last_cursor = '', last_synced_at = ?,
		total_count = ?, last_attempt_complete = 1 WHERE resource_type = ? AND scope_key = ?
		AND (`+cacheRemovalsSQL+`) = ?`, watermark.UTC().Format(time.RFC3339), count, resource, scope, resource, expectedRemovals)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("cache rows or checkpoint scope changed during the %s offset walk; retry sync", resource)
	}
	return err
}
