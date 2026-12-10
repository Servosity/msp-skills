// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam != "cursor" || r.nextPath != "next_cursor" {
		return nil
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(data, &envelope) != nil || envelope == nil {
		return nil
	}
	raw, _ := rawAtPath(envelope, r.nextPath)
	if raw == nil {
		return nil
	}
	var next string
	if raw != nil && json.Unmarshal(raw, &next) != nil {
		return nil
	}
	if next != "" && next == params[r.cursorParam] {
		return nil
	}
	return &liveListPage{next: next, flag: "--cursor"}
}
