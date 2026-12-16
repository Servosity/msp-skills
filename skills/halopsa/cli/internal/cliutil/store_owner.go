// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// ReadStoreOwnerMarker accepts a legacy database ownership claim only from a
// trusted directory and file. The caller chooses its scoped database on error.
func ReadStoreOwnerMarker(path string) ([]byte, error) {
	dir := filepath.Dir(path)
	parent, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !parent.IsDir() || isReparsePoint(parent) {
		return nil, errors.New("invalid database marker parent")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	handle, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	fi, err := handle.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(parent, fi) {
		return nil, errors.New("database marker parent changed")
	}
	if err := verifyCredentialUpdateDir(handle, dir); err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	link, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !link.Mode().IsRegular() || isReparsePoint(link) {
		return nil, errors.New("invalid database marker")
	}
	f, err := openNoFollowRegular(root, name, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(link, fi) || fi.Size() > 128 {
		return nil, errors.New("invalid database marker")
	}
	if err := verifyStoreOwnerHandle(f, fi, path); err != nil {
		return nil, err
	}
	b, err := readBoundedOwnerMarker(f)
	if err != nil {
		return nil, err
	}
	entry, err := root.Lstat(name)
	if err != nil || isReparsePoint(entry) || !os.SameFile(entry, fi) {
		return nil, errors.New("database marker changed during read")
	}
	current, err := os.Lstat(dir)
	if err != nil || !os.SameFile(parent, current) {
		return nil, errors.New("database marker directory changed")
	}
	return b, nil
}

func readBoundedOwnerMarker(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, 129))
	if err != nil {
		return nil, err
	}
	if len(b) > 128 {
		return nil, errors.New("oversized database marker")
	}
	return b, nil
}
