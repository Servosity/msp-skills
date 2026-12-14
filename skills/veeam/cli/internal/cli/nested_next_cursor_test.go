// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestSyncNestedPagingCursor(t *testing.T) {
	for _, tc := range []struct{ envelope, want string }{
		{`{"paging":{"next":{"after":"10","link":"https://example.invalid/rows?after=11"}}}`, "10"},
		{`{"paging":{"next":{"link":"https://example.invalid/rows?after=11"}}}`, cursorFromNextURL("https://example.invalid/rows?after=11", "after")},
		{`{"paging":{}}`, ""},
	} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.envelope), &fields); err != nil {
			t.Fatal(err)
		}
		got, _ := extractPaginationFromEnvelope(fields, "after", "")
		if got != tc.want {
			t.Errorf("cursor for %s = %q, want %q", tc.envelope, got, tc.want)
		}
	}
}
