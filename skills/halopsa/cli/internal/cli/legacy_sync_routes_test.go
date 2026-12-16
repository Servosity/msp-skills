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
	for _, key := range []string{"lap-safe-cancel", "lap-safe-complete"} {
		if _, err := syncResourcePath(key); err == nil || slices.Contains(defaults, key) {
			t.Errorf("locker action %s exposed to sync", key)
		}
	}
}

func TestLegacyIncrementalFilters(t *testing.T) {
	for _, tc := range []struct{ resource, param string }{
		{"agent-check-in", "start_date"},
		{"appointment", "start_date"},
		{"holiday", "start_date"},
		{"integration-data-get-it-glue", ""},
		{"integration-data-get-service-now-integration", ""},
		{"invoice", "start_date"},
		{"recurring-invoice", "start_date"},
		{"timesheet-event", "start_date"},
	} {
		if got := syncResourceSinceParam(tc.resource); got != tc.param {
			t.Errorf("%s incremental filter = %q; want %q", tc.resource, got, tc.param)
		}
	}
}
