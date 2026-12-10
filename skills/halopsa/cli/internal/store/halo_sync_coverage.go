// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"database/sql"
	"fmt"
	"time"
)

// HaloSyncState is the actual row observed before selecting a result scope.
// Missing scope or date provenance must be distinguishable from a new store.
type HaloSyncState struct {
	Exists        bool
	Scope, Cursor string
	Watermark     time.Time
	Count         int
	Complete      bool
}

func (s *Store) ReadHaloSyncState(resource string) (HaloSyncState, error) {
	return readHaloSyncState(s.db, resource)
}

func readHaloSyncState(q interface{ QueryRow(string, ...any) *sql.Row }, resource string) (HaloSyncState, error) {
	var state HaloSyncState
	var at sql.NullTime
	err := q.QueryRow(`SELECT scope_key, coalesce(last_cursor,''), last_synced_at, total_count, last_attempt_complete
 FROM sync_state WHERE resource_type=?`, resource).Scan(&state.Scope, &state.Cursor, &at, &state.Count, &state.Complete)
	if err == sql.ErrNoRows {
		return state, nil
	}
	state.Exists = err == nil
	state.Watermark = at.Time.UTC()
	return state, err
}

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
	Start                             *HaloSyncState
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
	// Publish the new scope and its first retry window in one transaction.
	// A concurrent walk or failed write must leave the observed scope intact.
	if c.Start != nil {
		current, err := readHaloSyncState(tx, c.Resource)
		if err != nil {
			return err
		}
		if current != *c.Start {
			return fmt.Errorf("sync checkpoint changed for %s", c.Resource)
		}
		if !current.Exists {
			_, err = tx.Exec(`INSERT INTO sync_state(resource_type, scope_key) VALUES (?,?)`, c.Resource, c.Scope)
		} else if current.Scope != c.Scope {
			_, err = tx.Exec(`UPDATE sync_state SET scope_key=?,last_cursor='',last_synced_at=NULL WHERE resource_type=?`, c.Scope, c.Resource)
		}
		if err != nil {
			return err
		}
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
