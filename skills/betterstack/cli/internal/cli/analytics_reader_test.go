// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"betterstack-pp-cli/internal/cliutil"
	"betterstack-pp-cli/internal/cliutil/testenv"
	"betterstack-pp-cli/internal/store"
)

func TestFleetReadOnlyOutput(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv(cliutil.MCPChildEnvVar, "1")
	t.Setenv("BETTERSTACK_NO_AUTO_REFRESH", "1")
	path := filepath.Join(t.TempDir(), "mirror.db")
	args := []string{"fleet", "--db", path}
	_, _, err := runRootArgs(t, args...)
	if err == nil || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("missing mirror: %v", err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected mirror stat: %v", err)
	}
	db, err := store.OpenWithContext(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{`{"id":"1","attributes":{"status":"up"}}`, `{"id":"2","attributes":{"status":"up"}}`} {
		if err := db.UpsertMonitors(json.RawMessage(row)); err != nil {
			t.Fatal(err)
		}
	}
	for resource, count := range map[string]int{"monitors": 2, "heartbeats": 0, "incidents": 0, "on-calls": 0} {
		if err := db.SaveSyncState(resource, "", count); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	out, _, err := runRootArgs(t, args...)
	var result struct{ Results fleetReport }
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || result.Results.Monitors.Total != 2 {
		t.Fatalf("expected both synced monitors in JSON output: %v, %q", err, out)
	}
	out, _, err = runRootArgs(t, append(args, "--json=false")...)
	if err != nil || !strings.Contains(out, "Monitors") {
		t.Fatalf("explicit human output: %v, %q", err, out)
	}
}
