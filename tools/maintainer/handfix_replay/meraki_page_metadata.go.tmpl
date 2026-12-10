// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"

	"cisco-meraki-pp-cli/internal/cli"
	"cisco-meraki-pp-cli/internal/mcp/bound"
)

// Fit the connector's Link instructions with each candidate page so the next
// vendor cursor becomes visible only once this API page has been consumed.
func merakiPageMetadata(metadata any, next string, pageable bool) bound.AnnotatedMetadata {
	return bound.AnnotatedMetadata{Output: metadata, Annotate: func(page map[string]any, total, returned int, localRemaining bool) {
		// The vendor may use truncated for its own paging policy. Link timing
		// depends on the rows still waiting within this refetched API page.
		counts := map[string]any{"truncated": localRemaining, "count": total, "returned_count": returned}
		// Only return the connector's three annotations. Vendor rows, numbers
		// and all other fields retain their original JSON representation.
		raw, err := json.Marshal(counts)
		if err != nil {
			return
		}
		text := cli.AnnotateMerakiNextPage(string(raw), next, pageable)
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(text), &fields) != nil {
			return
		}
		if string(fields["has_more"]) == "true" {
			page["has_more"] = true
		}
		for _, key := range []string{"pagination_note", "next_starting_after"} {
			if _, exists := page[key]; !exists && fields[key] != nil {
				page[key] = fields[key]
			}
		}
	}}
}
