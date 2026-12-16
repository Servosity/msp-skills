//go:build darwin

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cliutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLegacyProfileACLFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(path, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	read, owner := activeDarwinACLReader, activeDarwinOwnerUUID
	defer func() { activeDarwinACLReader, activeDarwinOwnerUUID = read, owner }()
	refuse := func() {
		t.Helper()
		if err := CheckOpenedProfileACL(f, path); err == nil {
			t.Fatal("expected ACL refusal")
		}
	}
	activeDarwinACLReader = nil
	refuse()
	activeDarwinACLReader = func(uintptr) ([]byte, error) { return nil, os.ErrPermission }
	refuse()
	activeDarwinACLReader = func(uintptr) ([]byte, error) { return []byte{1}, nil }
	refuse()
	activeDarwinACLReader = read
	if out, err := exec.Command("/bin/chmod", "+a", "everyone allow write", path).CombinedOutput(); err != nil {
		t.Fatalf("chmod: %v: %s", err, out)
	}
	activeDarwinOwnerUUID = func(*os.File) ([16]byte, error) { return [16]byte{}, os.ErrPermission }
	refuse()
}
