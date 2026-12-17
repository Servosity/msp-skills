//go:build !windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func openCredentialAt(parent *os.File, name string, writable bool) (*os.File, error) {
	flags := unix.O_RDONLY
	if writable {
		flags = unix.O_RDWR
	}
	return openatNoFollow(int(parent.Fd()), name, flags|unix.O_NONBLOCK)
}

func checkSingleCredentialLockLink(_ *os.File, fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink != 1 {
		return errors.New("credential lock requires a single link")
	}
	return nil
}
