// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strconv"

	"jamf-pro-pp-cli/internal/jamfpage"
)

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam != "page" {
		return nil
	}
	size := ""
	for _, key := range []string{"page-size", "pagesize", "size"} {
		if value := params[key]; value != "" {
			if size != "" && size != value {
				return nil
			}
			size = value
		}
	}
	window, ok := jamfpage.Requested(params["page"], size)
	if !ok {
		return nil
	}
	total, more, ok := window.Read(data)
	if !ok {
		return nil
	}
	page := &liveListPage{flag: "--page", count: &total}
	if more {
		page.next = strconv.Itoa(window.Number + 1)
	}
	return page
}
