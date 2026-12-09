// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import "encoding/json"

// NumericPageWithMetadata gives the registered read renderer a proven remote
// cursor before it divides the vendor page into local slices. It returns false
// when the vendor owns a control name or the renderer can only emit a preview.
func NumericPageWithMetadata(method string, data json.RawMessage, opts PageOptions, metadata any, field string, count int, current, next string) (string, bool) {
	const remoteNext = "_pp_numeric_next"
	var vendor map[string]json.RawMessage
	if json.Unmarshal(data, &vendor) != nil {
		return "", false
	}
	for _, reserved := range []string{remoteNext, "items", "next_cursor", "has_more"} {
		if _, exists := vendor[reserved]; exists {
			return "", false
		}
	}
	// A VSPC success can carry data and an empty errors array together.
	// The renderer selects items unambiguously. Restoring the shorter data
	// name afterwards can only reduce the encoded size.
	displayField := field
	if field == "data" {
		displayField = "items"
		vendor[displayField] = vendor[field]
		delete(vendor, field)
	}
	if _, hasCount := vendor["count"]; !hasCount {
		vendor["count"], _ = json.Marshal(count)
	}
	vendor["has_more"], _ = json.Marshal(next != "")
	if next != "" {
		vendor[remoteNext], _ = json.Marshal(next)
	}
	opts.RequestCursor = current
	opts.NextCursorPath = remoteNext
	opts.HasMoreField = "has_more"
	prepared, err := json.Marshal(vendor)
	if err != nil {
		return "", false
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(EndpointPageWithMetadata(method, prepared, opts, metadata)), &envelope) != nil {
		return "", false
	}
	page := envelope
	if metadata != nil {
		page = nil
		if json.Unmarshal(envelope["data"], &page) != nil {
			return "", false
		}
	}
	if page[displayField] == nil || page["has_more"] == nil || page[remoteNext] != nil {
		return "", false
	}
	if displayField != field {
		page[field] = page[displayField]
		delete(page, displayField)
	}
	// A bounded local slice can have more rows even on the last vendor page.
	page["has_more"], _ = json.Marshal(page["next_cursor"] != nil)
	if metadata != nil {
		envelope["data"], err = json.Marshal(page)
		if err != nil {
			return "", false
		}
	}
	encoded, err := json.Marshal(envelope)
	if err != nil || len(encoded) > MaxBytes {
		return "", false
	}
	return string(encoded), true
}
