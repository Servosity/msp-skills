// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestLegacyProfileStoreWindowsDACL(t *testing.T) {
	me, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(current, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	setDACL := func(aces string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + me + ")" + aces)
		if err != nil {
			t.Fatal(err)
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetNamedSecurityInfo(current, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
			nil, nil, dacl, nil); err != nil {
			t.Fatal(err)
		}
	}
	setDACL("")
	if data, err := Read(current, ""); err != nil || string(data) != "{}" {
		t.Fatalf("owner-only store: data=%q err=%v", data, err)
	}
	setDACL("(A;;FW;;;WD)")
	if data, err := Read(current, ""); !errors.Is(err, errUntrustedStore) || data != nil {
		t.Fatalf("untrusted DACL: data=%q err=%v", data, err)
	}
}
