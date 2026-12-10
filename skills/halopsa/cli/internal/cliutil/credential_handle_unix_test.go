//go:build !windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestVerifyCredsPermsUsesOpenedAliasTarget(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "private")
	link := filepath.Join(dir, "alias")
	other := filepath.Join(dir, "other")
	for _, p := range []string{original, other} {
		if err := os.WriteFile(p, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(original, link); err != nil {
		t.Fatal(err)
	}
	pinned, err := os.Stat(original)
	if err != nil {
		t.Fatal(err)
	}
	prev := activeDarwinACLReader
	defer func() { activeDarwinACLReader = prev }()
	called := false
	activeDarwinACLReader = func(fd uintptr) ([]byte, error) {
		called = true
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, link); err != nil {
			t.Fatal(err)
		}
		dup, err := unix.Dup(int(fd))
		if err != nil {
			t.Fatal(err)
		}
		f := os.NewFile(uintptr(dup), "verified")
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !os.SameFile(pinned, info) {
			t.Fatal("ACL checked a different file", err)
		}
		return darwinTestAttrList(nil, nil), nil
	}
	if err := VerifyCredsPerms(link); err != nil || !called {
		t.Fatal("linked credential verification", err, called)
	}
}
