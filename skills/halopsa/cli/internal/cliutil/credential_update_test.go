// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGlobalCredentialUpdateRollback(t *testing.T) {
	for _, kind := range []string{"regular", "missing", "alias", "changed-alias-target", "changed-replacement", "changed-content", "loose-source"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "credentials.toml")
			target := filepath.Join(dir, "original.toml")
			put := func(p, v string) {
				t.Helper()
				if err := os.WriteFile(p, []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func(p string) string {
				t.Helper()
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			if kind == "alias" || kind == "changed-alias-target" {
				put(target, "fixture-original")
				if err := os.Symlink(filepath.Base(target), path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			} else if kind != "missing" {
				put(path, "fixture-original")
			}
			if kind == "loose-source" {
				if runtime.GOOS == "windows" {
					t.Skip("POSIX mode fixture")
				}
				if err := os.Chmod(path, 0644); err != nil {
					t.Fatal(err)
				}
			}
			u, err := ReplaceGlobalCredentials(path, &Credentials{AccessToken: "fixture-new"})
			if kind == "loose-source" {
				if err == nil {
					u.Close()
					t.Fatal("accepted untrusted snapshot")
				}
				if read(path) != "fixture-original" {
					t.Fatal("modified untrusted entry")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer u.Close()
			if !strings.Contains(read(path), "fixture-new") {
				t.Fatal("missing published credential")
			}
			switch kind {
			case "changed-replacement":
				if err := os.Rename(path, path+".old"); err != nil {
					t.Fatal(err)
				}
				put(path, "other-writer")
			case "changed-content":
				put(path, "other-writer")
			case "changed-alias-target":
				if err := os.Rename(target, target+".old"); err != nil {
					t.Fatal(err)
				}
				put(target, "unrelated")
			}
			err = u.Restore()
			switch kind {
			case "changed-replacement", "changed-content":
				if err == nil || read(path) != "other-writer" {
					t.Fatal("replaced another writer's credentials")
				}
			case "changed-alias-target":
				if err == nil || read(target) != "unrelated" || !strings.Contains(read(path), "fixture-new") {
					t.Fatal("restored a retargeted alias")
				}
			case "missing":
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("created credentials survived rollback")
				}
			default:
				if err != nil || read(path) != "fixture-original" {
					t.Fatal("failed rollback", err)
				}
				if kind == "alias" {
					link, err := os.Readlink(path)
					if err != nil || link != filepath.Base(target) {
						t.Fatal("did not restore original alias", link, err)
					}
				}
			}
		})
	}
}

func TestOwnerMarkerRejectsOversizeRead(t *testing.T) {
	for _, size := range []int{128, 129, 512} {
		b, err := readBoundedOwnerMarker(strings.NewReader(strings.Repeat("a", size)))
		if (err == nil) != (size == 128) || size == 128 && len(b) != size {
			t.Fatalf("size %d: read %d, error %v", size, len(b), err)
		}
	}
}
