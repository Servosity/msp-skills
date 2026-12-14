//go:build !windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLegacyProfileStoreTrust(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RESOURCEGURU_CONFIG_DIR", t.TempDir())
	current, err := profileStorePath()
	if err != nil {
		t.Fatal(err)
	}
	check := func(wantProfile, wantRefusal bool) {
		t.Helper()
		profile, err := GetProfile("nightly")
		if wantRefusal {
			if profile != nil || err == nil || !strings.Contains(err.Error(), "untrusted profile store") {
				t.Fatalf("want trust refusal, got profile=%v error=%v", profile, err)
			}
		} else if err != nil || (profile != nil) != wantProfile {
			t.Fatalf("want profile=%v, got profile=%v error=%v", wantProfile, profile, err)
		}
	}
	check(false, false)
	write := func(path string) {
		t.Helper()
		body := `{"profiles":{"nightly":{"name":"nightly","values":{"tls-server-name":"example.test"}}}}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(current)
	check(true, false)
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("/bin/chmod", "+a", "everyone allow write", current).CombinedOutput()
		if err != nil {
			t.Fatalf("adding write ACL: %v: %s", err, out)
		}
		check(false, true)
		out, err = exec.Command("/bin/chmod", "-N", current).CombinedOutput()
		if err != nil {
			t.Fatalf("removing write ACL: %v: %s", err, out)
		}
		check(true, false)
	}
	if err := os.Chmod(current, 0o620); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(current, 0o700); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	// A valid store outside the selected directory cannot provide flags.
	outside := t.TempDir() + "/profiles.json"
	write(outside)
	if err := os.Symlink(outside, current); err != nil {
		t.Fatal(err)
	}
	if profile, err := GetProfile("nightly"); err == nil || profile != nil {
		t.Fatalf("external profile symlink applied: profile=%v err=%v", profile, err)
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	legacy, err := legacyProfileStorePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	write(legacy)
	check(true, false)
	write(current)
	if err := os.Chmod(current, 0o666); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(legacy, 0o666); err != nil {
		t.Fatal(err)
	}
	check(false, true)
}
