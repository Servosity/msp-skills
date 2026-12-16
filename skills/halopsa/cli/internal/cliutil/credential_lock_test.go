// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func TestCredentialLockRefusesUntrustedEntries(t *testing.T) {
	for _, kind := range []string{"link", "hardlink", "directory", "loose-file", "loose-parent", "linked-parent"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "fixture")
			if err := os.WriteFile(target, nil, 0600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "state")
			entry := path + ".lock"
			switch kind {
			case "link":
				if err := os.Symlink(target, entry); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			case "hardlink":
				if err := os.Link(target, entry); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(entry, 0700); err != nil {
					t.Fatal(err)
				}
			case "loose-parent", "loose-file":
				if runtime.GOOS == "windows" {
					t.Skip("POSIX permissions")
				}
				if kind == "loose-file" {
					if err := os.WriteFile(entry, nil, 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(entry, 0666); err != nil {
						t.Fatal(err)
					}
					target = entry
				} else {
					if err := os.Chmod(dir, 0777); err != nil {
						t.Fatal(err)
					}
					path = filepath.Join(dir, "new", "state")
				}
			case "linked-parent":
				alias := filepath.Join(t.TempDir(), "alias")
				if err := os.Symlink(dir, alias); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
				path = filepath.Join(alias, "state")
			}
			if err := WithCredentialLock(path, func() error { t.Fatal("entered the writer"); return nil }); err == nil {
				t.Fatal("accepted an untrusted lock")
			}
			fi, err := os.Stat(target)
			if err != nil || fi.Size() != 0 {
				t.Fatal("changed the fixture file", err)
			}
			if kind == "loose-parent" || kind == "linked-parent" {
				for _, absent := range []string{filepath.Join(dir, "new"), entry} {
					if _, err := os.Lstat(absent); !os.IsNotExist(err) {
						t.Fatal("created an entry in the refused parent", err)
					}
				}
			}
		})
	}
}

func TestCredentialLockSerializesProcesses(t *testing.T) {
	const worker = "HALOPSA_TEST_CREDENTIAL_LOCK_COUNTER"
	if counter := os.Getenv(worker); counter != "" {
		for i := 0; i < 12; i++ {
			err := WithCredentialLock(counter, func() error {
				b, err := os.ReadFile(counter)
				if err != nil {
					return err
				}
				n, err := strconv.Atoi(string(b))
				if err != nil {
					return err
				}
				return os.WriteFile(counter, []byte(strconv.Itoa(n+1)), 0600)
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	counter := filepath.Join(t.TempDir(), "counter")
	if err := os.WriteFile(counter, []byte("0"), 0600); err != nil {
		t.Fatal(err)
	}
	var children []*exec.Cmd
	for i := 0; i < 3; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCredentialLockSerializesProcesses$")
		cmd.Env = append(os.Environ(), worker+"="+counter)
		cmd.Stderr = os.Stderr
		cmd.Stdout = os.Stdout
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		children = append(children, cmd)
	}
	for _, cmd := range children {
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}
	b, err := os.ReadFile(counter)
	if err != nil || string(b) != "36" {
		t.Fatalf("counter %q, err %v", b, err)
	}
	b, err = os.ReadFile(counter + ".lock")
	if err != nil || string(b) != "\x00" {
		t.Fatalf("lock %x, err %v", b, err)
	}
}

func TestCredentialLockKeepsExistingEmptyEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	err := WithCredentialLock(path, func() error {
		st, err := os.Stat(path + ".lock")
		if err != nil {
			return err
		}
		if st.Size() != 0 {
			return fmt.Errorf("rewrote existing lock")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
