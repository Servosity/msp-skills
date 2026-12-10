// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"fmt"
	"time"
)

// HaloSyncCheckpoint commits a page's distinct-key evidence and its cursor
// together. Previous identifies the checkpoint from which the page was read.
type HaloSyncCheckpoint struct {
	Resource, Scope, Previous, Cursor string
	Count                             int
	Watermark                         time.Time
	Walk                              string
	Page                              int
	NewKeys                           []byte
	ResetCoverage                     bool
}

func (s *Store) SaveHaloSyncCheckpoint(c HaloSyncCheckpoint) error {
	s.lockForWrite()
	defer s.unlockAfterWrite()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS halo_sync_coverage (
		resource TEXT NOT NULL, walk TEXT NOT NULL, page INTEGER NOT NULL, keys BLOB NOT NULL,
		PRIMARY KEY(resource, walk, page)) WITHOUT ROWID`); err != nil {
		return err
	}
	var at any
	if !c.Watermark.IsZero() {
		at = c.Watermark.UTC().Format(time.RFC3339)
	}
	r, err := tx.Exec(`UPDATE sync_state SET last_cursor=?, total_count=?, last_synced_at=coalesce(?,last_synced_at),
		last_attempt_complete=? WHERE resource_type=? AND scope_key=? AND coalesce(last_cursor,'')=?`,
		c.Cursor, c.Count, at, at != nil, c.Resource, c.Scope, c.Previous)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("sync checkpoint changed for %s", c.Resource)
	}
	// A new walk drops abandoned evidence. A finished walk releases its
	// evidence in the same transaction that clears its cursor.
	if c.Cursor == "" || c.ResetCoverage || (c.Page == 1 && c.NewKeys != nil) {
		if _, err := tx.Exec("DELETE FROM halo_sync_coverage WHERE resource=?", c.Resource); err != nil {
			return err
		}
	}
	if c.NewKeys != nil {
		if _, err := tx.Exec("INSERT INTO halo_sync_coverage(resource,walk,page,keys) VALUES(?,?,?,?)", c.Resource, c.Walk, c.Page, c.NewKeys); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ReadHaloSyncCoverage(resource, walk string, pages int, visit func([]byte) error) error {
	rows, err := s.db.Query("SELECT page,keys FROM halo_sync_coverage WHERE resource=? AND walk=? AND page<=? ORDER BY page", resource, walk, pages)
	if err != nil {
		return err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var page int
		var keys []byte
		if err := rows.Scan(&page, &keys); err != nil {
			return err
		}
		count++
		if count != page {
			return fmt.Errorf("%s coverage is missing page %d", resource, count)
		}
		if err := visit(keys); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != pages {
		return fmt.Errorf("%s coverage has %d pages, expected %d", resource, count, pages)
	}
	return nil
}
