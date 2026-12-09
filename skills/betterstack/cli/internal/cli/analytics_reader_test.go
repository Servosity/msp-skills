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
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	out, _, err := runRootArgs(t, args...)
	if err != nil || !json.Valid([]byte(out)) {
		t.Fatalf("expected one JSON value: %v, %q", err, out)
	}
	out, _, err = runRootArgs(t, append(args, "--json=false")...)
	if err != nil || !strings.Contains(out, "Monitors") {
		t.Fatalf("explicit human output: %v, %q", err, out)
	}
}
