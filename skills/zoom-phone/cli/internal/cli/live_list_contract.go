// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam != "next_page_token" || r.nextPath != "next_page_token" {
		return nil
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(data, &envelope) != nil || envelope == nil {
		return nil
	}
	raw, _ := rawAtPath(envelope, r.nextPath)
	var next string
	if raw != nil && json.Unmarshal(raw, &next) != nil {
		return nil
	}
	if next != "" && next == params[r.cursorParam] {
		return nil
	}
	return &liveListPage{next: next, flag: "--page-token"}
}
