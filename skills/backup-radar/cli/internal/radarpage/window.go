// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package radarpage validates the three one-based Backup Radar v2 list windows.
package radarpage

import (
	"encoding/json"
	"strconv"
)

const Page = "Page"
const Size = "Size"

type Window struct{ Number, Size int }

func Requested(params map[string]string) (Window, bool) {
	w := Window{Number: 1, Size: 50}
	for key, dst := range map[string]*int{Page: &w.Number, Size: &w.Size} {
		if s := params[key]; s != "" {
			v, err := strconv.Atoi(s)
			if err != nil || v < 1 {
				return Window{}, false
			}
			*dst = v
		}
	}
	return w, w.Size <= 1000
}
func (w Window) Read(data []byte) (total int, more bool, ok bool) {
	var p struct {
		Total, Page, PageSize, TotalPages *int
		Results                           []json.RawMessage
	}
	if w.Size < 1 || w.Number < 1 || json.Unmarshal(data, &p) != nil || p.Results == nil || p.Total == nil || p.Page == nil || p.PageSize == nil || p.TotalPages == nil || *p.Total < 0 || *p.Page != w.Number || *p.PageSize != w.Size {
		return
	}
	total = *p.Total
	pages := total / w.Size
	if total%w.Size != 0 {
		pages++
	}
	if pages != *p.TotalPages || w.Number > pages {
		return total, false, len(p.Results) == 0 && pages == *p.TotalPages
	}
	remaining := total - (w.Number-1)*w.Size
	if len(p.Results) != min(remaining, w.Size) {
		return 0, false, false
	}
	return total, w.Number < pages, true
}
