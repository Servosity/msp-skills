// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"backup-radar-pp-cli/internal/radarpage"
	"encoding/json"
	"strconv"
)

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam == radarpage.Page {
		w, ok := radarpage.Requested(params)
		if !ok {
			return nil
		}
		total, more, valid := w.Read(data)
		if !valid {
			return nil
		}
		p := &liveListPage{count: &total, flag: "--page"}
		if more {
			p.next = strconv.Itoa(w.Number + 1)
		}
		return p
	}
	if r.cursorParam != "cursor" || r.nextPath != "next_cursor" {
		return nil
	}
	var p struct {
		Data  []json.RawMessage
		Next  json.RawMessage `json:"next_cursor"`
		Count *int            `json:"total_count"`
	}
	if json.Unmarshal(data, &p) != nil || p.Data == nil {
		return nil
	}
	page := &liveListPage{flag: "--cursor"}
	if p.Count != nil && *p.Count >= 0 {
		page.count = p.Count
	}
	if p.Next == nil {
		return page
	}
	if json.Unmarshal(p.Next, &page.next) != nil || (page.next != "" && page.next == params["cursor"]) {
		return nil
	}
	return page
}
