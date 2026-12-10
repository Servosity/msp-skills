// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnsfilter-pp-cli/internal/cliutil/testenv"
)

func TestSyncPreviewParentSelection(t *testing.T) {
	testenv.Isolate(t)
	syncHFServer(t, func(path string) (string, bool) {
		t.Errorf("preview sent a request to %s", path)
		return "", false
	})
	for _, tc := range []struct {
		resources       string
		needsCheckpoint bool
	}{
		{"networks", false},
		{"networks,lan_ips", false},
		{"lan_ips,networks", false},
		{"lan_ips", true},
		{"organizations,lan_ips", true},
		{"organizations,invoices", false},
	} {
		t.Run(tc.resources, func(t *testing.T) {
			dir := t.TempDir()
			out, err := syncHFRun("sync", "--dry-run", "--home", dir, "--db", filepath.Join(dir, "mirror.db"), "--resources", tc.resources)
			if (err != nil) != tc.needsCheckpoint || strings.Contains(out, "parent_collection_incomplete") != tc.needsCheckpoint {
				t.Fatalf("wrong parent readiness for %s: %v\n%s", tc.resources, err, out)
			}
			if !tc.needsCheckpoint {
				var result struct {
					DryRun bool `json:"dry_run"`
				}
				if err := json.Unmarshal([]byte(out), &result); err != nil || !result.DryRun {
					t.Fatalf("missing preview: %s", out)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("preview changed mirror directory: %v, %v", entries, err)
			}
		})
	}

	t.Run("child with certified parent", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "mirror.db")
		syncHFSeed(t, path, "networks")
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		syncHFRunOK(t, "sync", "--dry-run", "--home", dir, "--db", path, "--resources", "lan_ips")
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("preview changed the certified mirror: %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || entries[0].Name() != "mirror.db" {
			t.Fatalf("preview left new files: %v, %v", entries, err)
		}
	})
}
