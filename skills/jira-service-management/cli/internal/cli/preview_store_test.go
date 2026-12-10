// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"jira-service-management-pp-cli/internal/cliutil"
)

func TestPreviewBeforeLocalStore(t *testing.T) {
	restore, err := cliutil.SetHomeOverride(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)
	profilePath, err := profileReadPath()
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"profile", "save", "fixture"}, {"profile", "delete", "fixture"}, {"search", "fixture"}, {"sync"}} {
		cmd, rest, err := RootCmd().Find(args)
		if err != nil || cmd == nil || cmd.RunE == nil || (cmd.Name() != "save" && cmd.Name() != "delete" && cmd.Name() != args[0]) {
			continue
		}
		// Use a fresh root per invocation so its inherited flags belong to this run.
		if err := cmd.Root().PersistentFlags().Set("dry-run", "true"); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Root().PersistentFlags().Set("json", "true"); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "never-open.db")
		if f := cmd.Flags().Lookup("db"); f != nil {
			if err := cmd.Flags().Set("db", path); err != nil {
				t.Fatal(err)
			}
		}
		if cmd.Name() == "search" {
			if err := cmd.Root().PersistentFlags().Set("data-source", "local"); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetContext(t.Context())
		if err := cmd.RunE(cmd, rest); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		var result struct {
			DryRun bool `json:"dry_run"`
		}
		if err := json.Unmarshal(out.Bytes(), &result); err != nil || !result.DryRun {
			t.Fatalf("%v: expected a preview, got %q", args, out.String())
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%v: preview opened %s: %v", args, path, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(profilePath)); !os.IsNotExist(err) {
		t.Fatalf("preview created a config directory at %s: %v", filepath.Dir(profilePath), err)
	}
}
