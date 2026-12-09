// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package vspcpage reads the VSPC PagingInformation response contract.
package vspcpage

import (
	"encoding/json"
	"strconv"
)

const Offset = "offset"
const Limit = "limit"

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

// VSPC echoes the request offset and reports the actual count separately
// from the collection total. A short server page advances by its actual count.
func (w Window) Read(data json.RawMessage) (total int, next int, more bool, ok bool) {
	var body struct {
		Data   []json.RawMessage `json:"data"`
		Errors []json.RawMessage `json:"errors"`
		Meta   struct {
			Page struct {
				Total  *int `json:"total"`
				Count  *int `json:"count"`
				Offset *int `json:"offset"`
			} `json:"pagingInfo"`
		} `json:"meta"`
	}
	if json.Unmarshal(data, &body) != nil || body.Data == nil || len(body.Errors) != 0 {
		return
	}
	page := body.Meta.Page
	if page.Total == nil || page.Count == nil || page.Offset == nil || *page.Count != len(body.Data) || *page.Offset != w.Start {
		return
	}
	total = *page.Total
	if total < 0 || w.Start < 0 || w.Size < 1 || len(body.Data) > w.Size {
		return 0, 0, false, false
	}
	if w.Start >= total {
		return total, 0, false, len(body.Data) == 0
	}
	remaining := total - w.Start
	if len(body.Data) == 0 || len(body.Data) > remaining {
		return 0, 0, false, false
	}
	next = w.Start + len(body.Data)
	return total, next, next < total, true
}
