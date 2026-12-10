// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam != "cursor" || r.nextPath != "meta.paging.nextCursor" {
		return nil
	}
	var page map[string]json.RawMessage
	if json.Unmarshal(data, &page) != nil || !isJSONArray(page["data"]) {
		return nil
	}
	// Both forms carry a cursor parameter for the original request.
	next := resolvePaginatedNextCursor(page, r.nextPath, r.cursorParam)
	if next != "" && next == params[r.cursorParam] {
		return nil
	}
	result := &liveListPage{next: next, flag: "--cursor"}
	var meta struct {
		Paging struct {
			Total *int `json:"total"`
		} `json:"paging"`
	}
	if json.Unmarshal(page["meta"], &meta) == nil && meta.Paging.Total != nil && *meta.Paging.Total >= 0 {
		result.count = meta.Paging.Total
	}
	return result
}
