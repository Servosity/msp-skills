// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

func declaredSyncCount(data json.RawMessage) (int, bool, bool) {
	var page struct {
		Total int             `json:"total_count"`
		Data  json.RawMessage `json:"data"`
		Next  *string         `json:"next_cursor"`
	}
	ok := json.Unmarshal(data, &page) == nil && isJSONArray(page.Data)
	return page.Total, page.Next == nil, ok
}
