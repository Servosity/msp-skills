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
		{"communications", "/v1/communications/types", true},
		{"communications-groups", "/v1/communications/groups", true},
	} {
		path, err := syncResourcePath(tc.resource)
		if err != nil || path != tc.path {
			t.Errorf("%s route = %q, %v; want %q", tc.resource, path, err, tc.path)
		}
		if got := slices.Contains(defaults, tc.resource); got != tc.byDefault {
			t.Errorf("%s in default sync = %v; want %v", tc.resource, got, tc.byDefault)
		}
	}
}

func TestLegacyIncrementalFilters(t *testing.T) {
	for _, tc := range []struct{ resource, param string }{
		{"incidents", "filter[updated_at][gt]"},
		{"shifts", ""},
	} {
		if got := syncResourceSinceParam(tc.resource); got != tc.param {
			t.Errorf("%s incremental filter = %q; want %q", tc.resource, got, tc.param)
		}
	}
}
