// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// PreviewSyncComplete reads a checkpoint without creating SQLite's WAL or SHM
// files. A database with unapplied journal changes cannot certify a preview.
func PreviewSyncComplete(ctx context.Context, dbPath, resource string) (bool, error) {
	before, err := os.Stat(dbPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, pending := sqliteJournalPending(dbPath); pending {
		return false, nil
	}
	path, err := filepath.Abs(dbPath)
	if err != nil {
		return false, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	db, err := openReadOnlySQLite(ctx, uri.String())
	if err != nil {
		return false, err
	}
	defer db.Close()
	var complete bool
	err = db.QueryRowContext(ctx, "SELECT last_attempt_complete FROM sync_state WHERE resource_type = ?", resource).Scan(&complete)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading sync checkpoint for %s: %w", resource, err)
	}
	after, err := os.Stat(dbPath)
	if err != nil {
		return false, err
	}
	_, pending := sqliteJournalPending(dbPath)
	return complete && !pending && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()), nil
}
