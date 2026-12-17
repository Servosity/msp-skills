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
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := os.Rename(path, path+".old"); err != nil {
			t.Fatal(err)
		}
		put("replacement")
		data, err := readOpenedStore(f, path)
		if foreign {
			if data != nil || !errors.Is(err, errUntrustedStore) {
				t.Fatalf("read file with foreign grant: %q %v", data, err)
			}
		} else if err != nil || string(data) != "original" {
			t.Fatalf("read wrong file: %q %v", data, err)
		}
	}
}
