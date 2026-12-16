// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cliutil

import (
	"os"
	"runtime"
)

// CheckOpenedProfileACL checks the caller's descriptor. The path is for
// diagnostics only. The caller separately verifies file type, owner and mode.
func CheckOpenedProfileACL(f *os.File, path string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	if f == nil || activeDarwinACLReader == nil || activeDarwinOwnerUUID == nil {
		return errDarwinACLDecode
	}
	return rejectDarwinForeignFile(f, path, "profile store", darwinACLScopeFile)
}
