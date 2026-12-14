//go:build !windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"fmt"
	"os"
	"syscall"
)

func openStore(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) // #nosec G304 -- app-derived profile path; check and read use this descriptor.
}

func checkStore(f *os.File, fi os.FileInfo, path string) error {
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("group/world-accessible (mode %#o); set mode 0600", perm)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("owner is not the current user")
	}
	return rejectDarwinForeignFile(f, path, "profile store", darwinACLScopeFile)
}
