// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewSyncCompleteLeavesCheckpointFilesAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mirror.db")
	check := func(want bool) {
		t.Helper()
		got, err := PreviewSyncComplete(t.Context(), path, "networks")
		if err != nil || got != want {
			t.Fatalf("complete=%t, want %t: %v", got, want, err)
		}
	}
	check(false)
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSyncState("networks", "", 2); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	check(true)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "mirror.db" {
		t.Fatalf("preview left %v: %v", entries, err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SaveSyncProgress("networks", "next", 1); err != nil {
		t.Fatal(err)
	}
	check(false)
}
