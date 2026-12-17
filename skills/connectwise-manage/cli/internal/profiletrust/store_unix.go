//go:build !windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"fmt"
	"os"
	"syscall"

	"connectwise-manage-pp-cli/internal/cliutil"
)

func openStore(root *os.Root) (*os.File, error) {
	return root.OpenFile("profiles.json", os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

func checkStore(f *os.File, fi os.FileInfo, path string) error {
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("group/world-accessible (mode %#o); set mode 0600", perm)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int64(st.Uid) != int64(os.Geteuid()) {
		return fmt.Errorf("owner is not the current user")
	}
	return cliutil.CheckOpenedProfileACL(f, path)
}
