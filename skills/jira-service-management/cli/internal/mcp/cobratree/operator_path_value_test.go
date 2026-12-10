// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cobratree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOperatorPathValuesKeepBlankAndListSemantics(t *testing.T) {
	wd := t.TempDir()
	for _, key := range []string{"JIRA_SERVICE_MANAGEMENT_CA_CERT", "GOOGLE_APPLICATION_CREDENTIALS"} {
		if got := anchorOperatorPathValue(key, wd, "  credential.pem  "); got != filepath.Join(wd, "credential.pem") {
			t.Errorf("%s relative path = %q", key, got)
		}
		if got := anchorOperatorPathValue(key, wd, "  "); got != "  " {
			t.Errorf("%s blank path = %q", key, got)
		}
	}
	sep := string(os.PathListSeparator)
	value := "first" + sep + "second"
	want := filepath.Join(wd, "first") + sep + filepath.Join(wd, "second")
	if got := anchorOperatorPathValue("SSL_CERT_DIR", wd, value); got != want {
		t.Errorf("certificate directory list = %q, want %q", got, want)
	}
}

func TestOperatorPathSeparators(t *testing.T) {
	for _, path := range []string{"sub/../file", "sub" + string(filepath.Separator) + ".." + string(filepath.Separator) + "file"} {
		if !leavesWorkDir(path) {
			t.Errorf("parent component missed in %q", path)
		}
	}
	if leavesWorkDir("subį..įfile") {
		t.Error("a non-separator rune split a valid component")
	}
}
