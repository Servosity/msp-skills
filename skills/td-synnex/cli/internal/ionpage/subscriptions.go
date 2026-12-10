// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package ionpage reads the StreamOne subscription list's filtered total.
package ionpage

import (
	"encoding/json"
	"math"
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
func (w Window) Read(data json.RawMessage) (total *int, next int, more bool, ok bool) {
	var body struct {
		Items      []json.RawMessage `json:"items"`
		Pagination struct {
			Total *int `json:"totalSize"`
		} `json:"paginationResponse"`
	}
	if json.Unmarshal(data, &body) != nil || body.Items == nil || w.Start < 0 || w.Size < 1 || len(body.Items) > w.Size || len(body.Items) > math.MaxInt-w.Start {
		return
	}
	next = w.Start + len(body.Items)
	total = body.Pagination.Total
	if total == nil {
		// A full offset page without a count needs a probe of the next window.
		return nil, next, len(body.Items) == w.Size, true
	}
	if *total < 0 {
		return nil, 0, false, false
	}
	if w.Start >= *total {
		return total, 0, false, len(body.Items) == 0
	}
	if len(body.Items) == 0 || next > *total {
		return nil, 0, false, false
	}
	return total, next, next < *total, true
}
