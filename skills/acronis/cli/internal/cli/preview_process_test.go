// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Execute is the shipped entry point and includes post-run learning hooks.
func TestPreviewProcessLeavesHomeEmpty(t *testing.T) {
	if home := os.Getenv("MSP_TEST_PREVIEW_CHILD"); home != "" {
		// TestMain isolates its own home before invoking this test. Observe
		// the same directory the command uses on every supported OS.
		for key, value := range map[string]string{
			"HOME": home, "USERPROFILE": home,
			"XDG_CONFIG_HOME": filepath.Join(home, "config"), "XDG_DATA_HOME": filepath.Join(home, "data"),
			"XDG_STATE_HOME": filepath.Join(home, "state"), "XDG_CACHE_HOME": filepath.Join(home, "cache"),
			"LOCALAPPDATA": filepath.Join(home, "local"), "APPDATA": filepath.Join(home, "app"),
		} {
			t.Setenv(key, value)
		}
		for i, arg := range os.Args {
			if arg == "--" {
				os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
				if err := Execute(); err != nil {
					os.Exit(2)
				}
				os.Exit(0)
			}
		}
		os.Exit(3)
	}
	for _, tc := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"--data-source", "local", "search", "fixture"}, true},
		{[]string{"profile", "save", "fixture"}, true},
		{[]string{"profile", "delete", "fixture"}, true},
		{[]string{"--data-source", "invalid", "search", "fixture"}, false},
		{[]string{"--nonexistent-preview-flag"}, false},
	} {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			// Some vendor CLIs omit search. Exercise the operations they register.
			if tc.args[0] == "--data-source" {
				cmd, _, err := RootCmd().Find([]string{"search"})
				if err != nil || cmd.Name() != "search" {
					t.Skip("no search command")
				}
			}
			home := t.TempDir()
			args := append([]string{"-test.run=^TestPreviewProcessLeavesHomeEmpty$", "--", "--dry-run", "--json"}, tc.args...)
			proc := exec.Command(os.Args[0], args...)
			scratch := t.TempDir()
			proc.Env = []string{"MSP_TEST_PREVIEW_CHILD=" + home, "TMPDIR=" + scratch, "TEMP=" + scratch, "TMP=" + scratch}
			if systemRoot := os.Getenv("SystemRoot"); systemRoot != "" {
				proc.Env = append(proc.Env, "SystemRoot="+systemRoot)
			}
			out, err := proc.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Fatalf("%v: %v: %s", tc.args, err, out)
			}
			entries, err := os.ReadDir(home)
			if err != nil || len(entries) != 0 {
				t.Fatalf("preview %v left %v in home: %v", tc.args, entries, err)
			}
		})
	}
}

func TestPreviewBeforeParseUsesFlagArity(t *testing.T) {
	root := RootCmd()
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"--unknown-flag", "--dry-run"}, true},
		{[]string{"--dry-run", "--dry-run=false"}, false},
		{[]string{"--data-source", "--dry-run"}, false},
		{[]string{"--", "--dry-run"}, false},
	} {
		if got := argsRequestDryRun(root, tc.args); got != tc.want {
			t.Errorf("%v: preview = %t, want %t", tc.args, got, tc.want)
		}
	}
}
