// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"slices"
	"testing"
)

func TestLegacySyncResourceRoutes(t *testing.T) {
	defaults := defaultSyncResources()
	for _, tc := range []struct {
		resource, path string
		byDefault      bool
	}{
		{"halo_search", "/Search", true},
		{"integration-data", "/IntegrationData/Get/Jamf", true},
		{"integration-data-big-panda-get-device-list", "/IntegrationData/BigPanda/GetDeviceList", true},
		{"integration-data-search-dev-ops", "/IntegrationData/Search/DevOps", true},
		{"integration-data-search-jira", "/IntegrationData/Search/Jira", true},
		{"lap-safe", "/LapSafe/Get", true},
		{"lookup", "/Lookup", true},
	} {
		path, err := syncResourcePath(tc.resource)
		if err != nil || path != tc.path {
			t.Errorf("%s route = %q, %v; want %q", tc.resource, path, err, tc.path)
		}
		if got := slices.Contains(defaults, tc.resource); got != tc.byDefault {
			t.Errorf("%s in default sync = %v; want %v", tc.resource, got, tc.byDefault)
		}
	}
	if _, err := syncResourcePath("lap-safe-cancel"); err == nil || slices.Contains(defaults, "lap-safe-cancel") {
		t.Fatal("bulk sync must never call LapSafe/Cancel")
	}
}
