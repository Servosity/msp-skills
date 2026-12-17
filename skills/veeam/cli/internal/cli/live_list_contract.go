// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strconv"

	"veeam-pp-cli/internal/vspcpage"
)

func (r *liveListPageReader) readContinuation(data json.RawMessage, params map[string]string) *liveListPage {
	if r.cursorParam == vspcpage.Offset {
		w, ok := vspcpage.Requested(params)
		if !ok {
			return nil
		}
		total, offset, more, ok := w.Read(data)
		if !ok {
			return nil
		}
		page := &liveListPage{flag: "--offset", count: &total}
		if more {
			page.next = strconv.Itoa(offset)
		}
		return page
	}
	return nil
}
