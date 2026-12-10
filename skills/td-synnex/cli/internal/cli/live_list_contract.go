// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strconv"

	"td-synnex-pp-cli/internal/ionpage"
)

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam == ionpage.Offset {
		w, ok := ionpage.Requested(params)
		if !ok {
			return nil
		}
		total, offset, more, ok := w.Read(data)
		if !ok {
			return nil
		}
		page := &liveListPage{flag: "--pagination-offset", count: &total}
		if more {
			page.next = strconv.Itoa(offset)
		}
		return page
	}
	if r.cursorParam != "pageToken" || r.nextPath != "nextPageToken" {
		return nil
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(data, &envelope) != nil || envelope == nil {
		return nil
	}
	raw, _ := rawAtPath(envelope, r.nextPath)
	if raw == nil {
		// The optional nextPageToken is omitted on terminal collection responses.
		var rows []json.RawMessage
		if json.Unmarshal(envelope[r.collection], &rows) == nil && rows != nil {
			return &liveListPage{}
		}
		return nil
	}
	var next string
	if raw != nil && json.Unmarshal(raw, &next) != nil {
		return nil
	}
	if next != "" && next == params[r.cursorParam] {
		return nil
	}
	return &liveListPage{next: next, flag: "--page-token"}
}
