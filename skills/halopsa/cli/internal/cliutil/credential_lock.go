// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"errors"
	"os"
	"path/filepath"
)

// WithCredentialLock shares the lock name and OS lock used by earlier writers.
// Verify the directory and the opened lock before running the credential writer.
func WithCredentialLock(path string, fn func() error) error {
	if path == "" {
		return errors.New("empty credential lock path")
	}
	mu := fileLockFor(path)
	mu.Lock()
	defer mu.Unlock()
	dir := filepath.Dir(path)
	root, err := credentialLockDirectory(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	name := filepath.Base(path) + ".lock"
	if err := checkCredentialLockParent(parent, dir); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	created := err == nil
	if errors.Is(err, os.ErrExist) {
		f, err = openCredentialAt(parent, name, true)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	check := func() error {
		if err := checkCredentialLockParent(parent, dir); err != nil {
			return err
		}
		fi, err := f.Stat()
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() || isReparsePoint(fi) {
			return errors.New("invalid credential lock file type")
		}
		if err := verifyPrivateCredentialFile(f, name); err != nil {
			return err
		}
		if err := checkSingleCredentialLockLink(f, fi); err != nil {
			return err
		}
		entry, err := root.Lstat(name)
		if err != nil || isReparsePoint(entry) || !os.SameFile(entry, fi) {
			return errors.New("credential lock entry changed")
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	if err := lockFile(f); err != nil {
		return err
	}
	defer unlockFile(f)
	if err := check(); err != nil {
		return err
	}
	// Legacy locks have one sentinel byte. Both OS locks also cover an
	// empty existing file, so initialization only writes to our new file.
	if created {
		if _, err := f.WriteAt([]byte{0}, 0); err != nil {
			return err
		}
	}
	return fn()
}

func checkCredentialLockParent(f *os.File, dir string) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	named, err := os.Lstat(dir)
	if err != nil || !named.IsDir() || isReparsePoint(named) || !os.SameFile(fi, named) {
		return errors.New("invalid credential lock directory")
	}
	return verifyCredentialUpdateDir(f, dir)
}

// Create missing components beneath a verified directory. An existing path
// aliases the intended directory only when its named entry and handle agree.
func credentialLockDirectory(dir string) (*os.Root, error) {
	root, err := os.OpenRoot(dir)
	if err == nil {
		return root, nil
	}
	if !errors.Is(err, os.ErrNotExist) || filepath.Dir(dir) == dir {
		return nil, err
	}
	parentDir := filepath.Dir(dir)
	root, err = credentialLockDirectory(parentDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	parent, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	if err := checkCredentialLockParent(parent, parentDir); err != nil {
		return nil, err
	}
	name := filepath.Base(dir)
	if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	child, err := root.Lstat(name)
	if err != nil || !child.IsDir() || isReparsePoint(child) {
		return nil, errors.New("invalid new credential lock directory")
	}
	return root.OpenRoot(name)
}
