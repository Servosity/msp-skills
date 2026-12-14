// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"os"

	"golang.org/x/sys/windows"
)

func openStore(path string) (*os.File, error) {
	return os.Open(path) // #nosec G304 -- app-derived profile path; check and read use this handle.
}

func checkStore(f *os.File, _ os.FileInfo, _ string) error {
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	me, err := currentUserSID()
	if err != nil {
		return err
	}
	return evalCredsSecurityResolved(sd.String(), me, resolveSDDLAlias)
}
