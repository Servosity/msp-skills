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
	checkACL := func(path string) {
		t.Helper()
		if runtime.GOOS != "darwin" {
			return
		}
		chmod := func(args ...string) {
			t.Helper()
			if out, err := exec.Command("/bin/chmod", append(args, path)...).CombinedOutput(); err != nil {
				t.Fatalf("chmod %v: %v: %s", args, err, out)
			}
		}
		name, err := exec.Command("/usr/bin/id", "-un").Output()
		if err != nil {
			t.Fatal(err)
		}
		chmod("+a", "user:"+strings.TrimSpace(string(name))+" allow read,write")
		check(true, false)
		chmod("+a", "everyone allow write")
		check(false, true)
		chmod("-N")
		chmod("+a", "everyone deny delete")
		check(true, false)
		chmod("-N")
		check(true, false)
	}
	checkACL(current)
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
	checkACL(legacy)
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
