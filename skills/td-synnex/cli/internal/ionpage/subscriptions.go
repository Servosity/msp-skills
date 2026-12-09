// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package ionpage reads the StreamOne subscription list's filtered total.
package ionpage

import (
	"encoding/json"
	"strconv"
)

const Offset = "pagination.offset"
const Limit = "pagination.limit"

type Window struct{ Start, Size int }

func Requested(params map[string]string) (Window, bool) {
	w := Window{Size: 100}
	for key, target := range map[string]*int{Offset: &w.Start, Limit: &w.Size} {
		if text := params[key]; text != "" {
			v, err := strconv.Atoi(text)
			if err != nil || v < 0 {
				return Window{}, false
			}
			*target = v
		}
	}
	return w, w.Size > 0
}

// totalSize is filtered; the separate top-level totalCount can include other
// subscriptions. Advance by rows received so a server-side clamp skips none.
func (w Window) Read(data json.RawMessage) (total int, next int, more bool, ok bool) {
	var body struct {
		Items      []json.RawMessage `json:"items"`
		Pagination struct {
			Total *int `json:"totalSize"`
		} `json:"paginationResponse"`
	}
	if json.Unmarshal(data, &body) != nil || body.Pagination.Total == nil || body.Items == nil {
		return
	}
	total = *body.Pagination.Total
	if total < 0 || w.Start < 0 || w.Size < 1 || len(body.Items) > w.Size {
		return 0, 0, false, false
	}
	if w.Start >= total {
		return total, 0, false, len(body.Items) == 0
	}
	remaining := total - w.Start
	if len(body.Items) == 0 || len(body.Items) > remaining {
		return 0, 0, false, false
	}
	next = w.Start + len(body.Items)
	return total, next, next < total, true
}
