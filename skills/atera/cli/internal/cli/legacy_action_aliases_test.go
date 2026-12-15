// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"strings"
	"testing"
)

func TestLegacyActionAliases(t *testing.T) {
	root := RootCmd()
	for alias, want := range map[string]string{
		"customvalues create": "POST /customvalues/agentfield/{agentId}/{fieldName}",
		"tickets create":      "POST /tickets/billableduration",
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
