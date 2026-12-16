//go:build darwin

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLegacyProfileDescriptorACL(t *testing.T) {
	// Replace the pathname just before the native ACL call. Both the
	// permission decision and the returned bytes must follow the old file.
	for _, foreign := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "profiles.json")
		put := func(body string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		put("original")
		if foreign {
			if out, err := exec.Command("/bin/chmod", "+a", "everyone allow read", path).CombinedOutput(); err != nil {
				t.Fatalf("chmod: %v: %s", err, out)
			}
		}
		read := activeDarwinACLReader
		activeDarwinACLReader = func(fd uintptr) ([]byte, error) {
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			put("replacement")
			return read(fd)
		}
		data, err := Read(path, "")
		activeDarwinACLReader = read
		if foreign {
			if data != nil || !errors.Is(err, errUntrustedStore) {
				t.Fatalf("read file with foreign grant: %q %v", data, err)
			}
		} else if err != nil || string(data) != "original" {
			t.Fatalf("read wrong file: %q %v", data, err)
		}
	}
}

func TestLegacyProfileACLFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(path, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	read, owner := activeDarwinACLReader, activeDarwinOwnerUUID
	defer func() { activeDarwinACLReader, activeDarwinOwnerUUID = read, owner }()
	refuse := func() {
		t.Helper()
		if data, err := Read(path, ""); data != nil || !errors.Is(err, errUntrustedStore) {
			t.Fatalf("expected refusal: %q %v", data, err)
		}
	}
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
