// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"strings"
)

// AnnotatedMetadata includes connector annotations in each candidate page's budget.
type AnnotatedMetadata struct {
	Output   any
	Annotate func(map[string]any)
}

// LocalReadPage fits the original GET collection and platform metadata in one
// pass. A resumed call selects the collection from the same vendor shape.
func LocalReadPage(data json.RawMessage, cursor string, metadata any) string {
	return renderReadPage(data, PageOptions{Cursor: cursor}, metadata, true)
}

// EndpointPageWithMetadata retains the incoming API cursor while fitting a
// typed read. Mutations keep the original endpoint response semantics.
func EndpointPageWithMetadata(method string, data json.RawMessage, opts PageOptions, metadata any) string {
	get := strings.EqualFold(method, "GET")
	configured := opts.CursorParam != "" || opts.ExternalContinuation
	if configured && (get || opts.ReadOnly) {
		return renderReadPage(data, opts, metadata, false)
	}
	result := EndpointPageResponse(method, data, opts)
	if metadata != nil {
		return WithMetadata(result, metadata)
	}
	return result
}

func readPageCollection(data json.RawMessage) (map[string]json.RawMessage, string, []json.RawMessage) {
	var items []json.RawMessage
	if json.Unmarshal(data, &items) == nil && items != nil {
		return nil, "items", items
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil {
		return nil, "", nil
	}
	if json.Unmarshal(obj["items"], &items) == nil && items != nil {
		return obj, "items", items
	}
	field := ""
	for name, raw := range obj {
		var candidate []json.RawMessage
		if json.Unmarshal(raw, &candidate) != nil || candidate == nil {
			continue
		}
		if field != "" {
			return obj, "", nil
		}
		field, items = name, candidate
	}
	return obj, field, items
}

func renderReadPage(data json.RawMessage, opts PageOptions, metadata any, local bool) string {
	obj, field, items := readPageCollection(data)
	annotations, _ := metadata.(AnnotatedMetadata)
	if annotations.Annotate != nil {
		metadata = annotations.Output
	}
	var meta map[string]json.RawMessage
	if metadata != nil {
		b, err := json.Marshal(metadata)
		if err == nil {
			_ = json.Unmarshal(b, &meta)
		}
	}
	wrap := func(page any, more bool) any {
		if obj, ok := page.(map[string]any); ok && annotations.Annotate != nil {
			annotations.Annotate(obj)
		}
		if meta == nil {
			return page
		}
		if !more {
			return map[string]any{"data": page, "meta": meta}
		}
		truncated := make(map[string]json.RawMessage, len(meta)+1)
		for k, v := range meta {
			truncated[k] = v
		}
		truncated["truncated"] = json.RawMessage("true")
		if _, exists := truncated["truncation_reasons"]; !exists {
			reasons, _ := json.Marshal([]map[string]any{{"kind": "mcp_output_limit", "configured": MaxBytes, "observed": len(data), "more_available": true}})
			truncated["truncation_reasons"] = reasons
		}
		return map[string]any{"data": page, "meta": truncated}
	}
	state, err := decodeEndpointCursor(opts.Cursor)
	if err != nil || state.Offset > len(items) || (local && state.UpstreamCursor != "") {
		return readPagePreview(data, wrap)
	}
	currentUpstream, nextUpstream := state.UpstreamCursor, ""
	if !local {
		if currentUpstream == "" {
			currentUpstream = opts.RequestCursor
		}
		nextUpstream = extractStringPath(data, opts.NextCursorPath)
		if nextUpstream == currentUpstream || explicitHasMoreFalse(data, opts) {
			nextUpstream = ""
		}
	}
	// An ambiguous wrapper can be forwarded as a whole vendor page. Never
	// issue a local offset for an array that cannot be selected again.
	if field == "" {
		var payload any = data
		next := presentedPageCursor(nextPageCursor(0, 0, currentUpstream, nextUpstream), opts)
		if obj != nil {
			page := make(map[string]any, len(obj)+2)
			for k, v := range obj {
				page[k] = v
			}
			hideUpstreamCursor(page, opts, next)
			if _, collision := obj["next_cursor"]; collision {
				page = map[string]any{"result": page}
			}
			if next != "" {
				page["next_cursor"] = next
			}
			payload = page
		}
		if b, err := json.Marshal(wrap(payload, next != "")); err == nil && len(b) <= MaxBytes {
			return string(b)
		}
		return readPagePreview(data, wrap)
	}
	build := func(subset []json.RawMessage, preview, next string) any {
		if len(subset) == 0 && preview == "" && state.Offset < len(items) {
			return json.RawMessage(readPagePreview(data, wrap))
		}
		page := make(map[string]any, len(obj)+7)
		for k, v := range obj {
			page[k] = v
		}
		if subset == nil {
			subset = []json.RawMessage{}
		}
		page[field] = subset
		next = presentedPageCursor(next, opts)
		if !local {
			hideUpstreamCursor(page, opts, next)
		}
		// If the vendor owns a control field, preserve its entire object
		// beneath result. The outer page owns the MCP control fields alone.
		if _, ownsCursor := obj["next_cursor"]; ownsCursor {
			page = map[string]any{"result": page}
		} else if _, ownsPreview := obj["item_preview"]; ownsPreview && preview != "" {
			page = map[string]any{"result": page}
		}
		if _, supplied := page["count"]; !supplied {
			total := len(items)
			if nextUpstream != "" || currentUpstream != "" {
				total = -1
			}
			page["count"] = total
		}
		if _, supplied := page["returned_count"]; !supplied {
			page["returned_count"] = len(subset)
		}
		if next != "" {
			page["next_cursor"] = next
			if local {
				if _, supplied := page["note"]; !supplied {
					page["note"] = localPageListNote
				}
			}
			if _, supplied := page["truncated"]; !supplied {
				page["truncated"] = true
			}
		}
		if preview != "" {
			page["item_preview"] = preview
		}
		return wrap(page, next != "" || preview != "")
	}
	b := fitJSONPageItems(items, state.Offset, currentUpstream, nextUpstream, build)
	if len(b) > 0 && len(b) <= MaxBytes {
		return string(b)
	}
	return readPagePreview(data, wrap)
}

func readPagePreview(data json.RawMessage, wrap func(any, bool) any) string {
	preview := json.RawMessage(previewEnvelope(data, endpointPreviewNote))
	if b, err := json.Marshal(wrap(preview, true)); err == nil && len(b) <= MaxBytes {
		return string(b)
	}
	return `{"data":{"resumable":false},"meta":{"truncated":true}}`
}
