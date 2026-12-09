// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"strings"
	"testing"
)

func TestLegacyActionAliases(t *testing.T) {
	root := RootCmd()
	for alias, want := range map[string]string{
		"documents append-content-library-item create": "POST /documents/{id}/append-content-library-item",
		"documents attachments-upload create":          "POST /documents/{id}/attachments?upload",
		"documents sections create":                    "POST /documents/{document_id}/sections/uploads",
		"documents send create":                        "POST /documents/{id}/send",
	} {
		cmd, rest, err := root.Find(strings.Fields(alias))
		if err != nil || len(rest) != 0 {
			t.Errorf("%s: unresolved, %v", alias, err)
			continue
		}
		if got := cmd.Annotations["pp:method"] + " " + cmd.Annotations["pp:path"]; got != want {
			t.Errorf("%s resolves to %s, want %s", alias, got, want)
		}
	}
}
