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
	return bound.AnnotatedMetadata{Output: metadata, Annotate: func(page map[string]any) {
		counts := make(map[string]any)
		for _, key := range []string{"truncated", "count", "returned_count", "_pp_truncated", "_pp_total_count", "_pp_returned_count"} {
			if value, exists := page[key]; exists {
				counts[key] = value
			}
		}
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
		for _, key := range []string{"has_more", "pagination_note", "next_starting_after"} {
			if _, exists := page[key]; !exists && fields[key] != nil {
				page[key] = fields[key]
			}
		}
	}}
}
