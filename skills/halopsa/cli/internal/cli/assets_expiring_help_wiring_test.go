// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"halopsa-pp-cli/internal/cliutil/testenv"
)

// TestNovelAssetsExpiringHelpWires smoke-tests that the assets expiring command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelAssetsExpiringHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	leaf, rest, err := cmd.Find([]string{"assets", "expiring"})
	if err != nil || len(rest) != 0 || leaf.CommandPath() != cmd.Name()+" assets expiring" {
		t.Fatalf("assets expiring resolved to %v with remaining arguments %v: %v", leaf, rest, err)
	}
	cmd.SetArgs([]string{"assets", "expiring", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("assets expiring --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "expiring"} {
		if !strings.Contains(help, want) {
			t.Fatalf("assets expiring --help missing %q in output:\n%s", want, help)
		}
	}
}
