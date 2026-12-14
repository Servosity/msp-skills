// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"strings"
)

// AnnotatedMetadata includes connector annotations in each candidate page's budget.
type AnnotatedMetadata struct {
	Output   any
	Annotate func(page map[string]any, total, returned int, localRemaining bool)
}

// LocalReadPage fits the original GET collection and platform metadata in one
// pass. A resumed call selects the collection from the same vendor shape.
func LocalReadPage(data json.RawMessage, cursor string, metadata any) string {
	return renderReadPage(data, PageOptions{Cursor: cursor}, metadata, true, nil)
}

// ReadPageSource describes the collection and continuations already resolved by
// a connector's vendor paging policy. Empty NextCursor means the last API page.
type ReadPageSource struct {
	CollectionField string
	Total           *int
	CurrentCursor   string
	NextCursor      string
}

// EndpointPageWithMetadata retains the incoming API cursor while fitting a
// typed read. Mutations keep the original endpoint response semantics.
func EndpointPageWithMetadata(method string, data json.RawMessage, opts PageOptions, metadata any, source ...ReadPageSource) string {
	get := strings.EqualFold(method, "GET")
	configured := opts.CursorParam != "" || opts.ExternalContinuation
	if opts.ReadOnly && len(source) == 1 {
		return renderReadPage(data, opts, metadata, false, &source[0])
	}
	if configured && (get || opts.ReadOnly) {
		return renderReadPage(data, opts, metadata, false, nil)
	}
	result := EndpointPageResponse(method, data, opts)
	if metadata != nil {
		return WithMetadata(result, metadata)
	}
	return result
}

func readPageCollection(data json.RawMessage, source *ReadPageSource) (map[string]json.RawMessage, string, []json.RawMessage) {
	var items []json.RawMessage
	if source == nil && json.Unmarshal(data, &items) == nil && items != nil {
		return nil, "items", items
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil {
		return nil, "", nil
	}
	if source != nil {
		field := source.CollectionField
		if field != "" && json.Unmarshal(obj[field], &items) == nil && items != nil {
			return obj, field, items
		}
		return obj, "", nil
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

// Keep the vendor token's exact wire representation, including large integers.
func readPageCursorValue(obj map[string]json.RawMessage, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	parts := strings.Split(path, ".")
	for _, part := range parts[:len(parts)-1] {
		var child map[string]json.RawMessage
		if json.Unmarshal(obj[part], &child) != nil {
			return ""
		}
		obj = child
	}
	raw := obj[parts[len(parts)-1]]
	var token string
	if json.Unmarshal(raw, &token) == nil {
		return token
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}

func renderReadPage(data json.RawMessage, opts PageOptions, metadata any, local bool, source *ReadPageSource) string {
	obj, field, items := readPageCollection(data, source)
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
	wrap := func(page any, limited bool) any {
		if meta == nil {
			return page
		}
		if !limited {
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
	cursorPath := strings.TrimSpace(opts.NextCursorPath)
	vendorCursor := readPageCursorValue(obj, cursorPath)
	currentUpstream, nextUpstream := state.UpstreamCursor, ""
	if source != nil {
		if field == "" {
			return readPagePreview(data, wrap)
		}
		currentUpstream, nextUpstream = source.CurrentCursor, source.NextCursor
	} else if !local {
		if currentUpstream == "" {
			currentUpstream = opts.RequestCursor
		}
		nextUpstream = vendorCursor
		if nextUpstream == currentUpstream || explicitHasMoreFalse(data, opts) {
			nextUpstream = ""
		}
	}
	// An ambiguous wrapper can be forwarded as a whole vendor page. Never
	// issue a local offset for an array that cannot be selected again.
	if field == "" {
		var payload any = data
		underlying := nextPageCursor(0, 0, currentUpstream, nextUpstream)
		next := presentedPageCursor(underlying, opts)
		if obj != nil {
			page := make(map[string]any, len(obj)+2)
			for k, v := range obj {
				page[k] = v
			}
			_, ownsMore := obj["has_more"]
			if _, ownsCursor := obj["next_cursor"]; ownsCursor || ownsMore {
				page = map[string]any{"result": page}
			}
			if next != "" {
				page["next_cursor"] = next
			}
			page["has_more"] = underlying != ""
			if annotations.Annotate != nil {
				annotations.Annotate(page, 0, 0, false)
			}
			payload = page
		}
		if b, err := json.Marshal(wrap(payload, false)); err == nil && len(b) <= MaxBytes {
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
		more := next != ""
		next = presentedPageCursor(next, opts)
		consumed := state.Offset + len(subset)
		if preview != "" {
			consumed++
		}
		localRemaining := consumed < len(items)
		limited := localRemaining || preview != ""
		if localRemaining && !local {
			// Release a vendor continuation only after this API page is consumed.
			// A same-named vendor field on an unpaged response remains ordinary data.
			if opts.ExternalContinuation || (source != nil && nextUpstream != "") {
				delete(page, "next_cursor")
			}
			if vendorCursor != "" {
				deletePresentedCursor(page, strings.Split(cursorPath, "."))
			}
		}
		// If the vendor owns a control field, preserve its entire object
		// beneath result. The outer page owns the MCP control fields alone.
		_, ownsMore := obj["has_more"]
		if _, ownsCursor := obj["next_cursor"]; ownsCursor || ownsMore {
			page = map[string]any{"result": page}
		} else if _, ownsPreview := obj["item_preview"]; ownsPreview && preview != "" {
			page = map[string]any{"result": page}
		}
		if _, supplied := page["count"]; !supplied {
			total := len(items)
			if source != nil && source.Total != nil {
				total = *source.Total
			} else if nextUpstream != "" || currentUpstream != "" {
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
		}
		if limited {
			if _, supplied := page["truncated"]; !supplied {
				page["truncated"] = true
			}
		}
		if preview != "" {
			page["item_preview"] = preview
		}
		page["has_more"] = more
		if annotations.Annotate != nil {
			annotations.Annotate(page, len(items), len(subset), localRemaining)
		}
		return wrap(page, limited)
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
