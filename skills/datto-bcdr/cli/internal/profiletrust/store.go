// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package profiletrust backports the same-handle config trust check for profile stores.
package profiletrust

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var errUntrustedStore = errors.New("untrusted profile store")

// Read checks the opened file before reading any bytes. Only a missing
// current store permits a fallback to the legacy location.
func Read(path, legacy string) ([]byte, error) {
	data, err := readStore(path)
	if os.IsNotExist(err) && legacy != "" {
		return readStore(legacy)
	}
	return data, err
}

func readStore(path string) ([]byte, error) {
	// The loader selects a directory. Only its profiles.json can supply
	// flags, and a link must not redirect the read outside that directory.
	if filepath.Base(path) != "profiles.json" {
		return nil, errUntrustedStore
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := openStore(root)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readOpenedStore(f, path)
}

func readOpenedStore(f *os.File, path string) ([]byte, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("checking open profile store %s: %v", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", errUntrustedStore, path)
	}
	if err := checkStore(f, fi, path); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", errUntrustedStore, path, err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		// Only an open failure may select the fallback or report an absent store.
		return nil, fmt.Errorf("reading open profile store %s: %v", path, err)
	}
	return data, nil
}
