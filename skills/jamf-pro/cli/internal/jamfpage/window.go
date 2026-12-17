// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Package jamfpage reads the zero-based page, page-size (or legacy pagesize)
// and totalCount contract of Jamf Pro API collection GETs.
package jamfpage

import (
	"encoding/json"
	"strconv"
)

type Window struct {
	Number int
	Size   int
}

func Requested(page, size string) (Window, bool) {
	w := Window{Size: 100}
	var err error
	if page != "" {
		w.Number, err = strconv.Atoi(page)
		if err != nil || w.Number < 0 {
			return Window{}, false
		}
	}
	if size != "" {
		w.Size, err = strconv.Atoi(size)
		if err != nil || w.Size < 1 {
			return Window{}, false
		}
	}
	return w, true
}

func (w Window) Read(data []byte) (count int, more bool, ok bool) {
	var page struct {
		Total   *int              `json:"totalCount"`
		Results []json.RawMessage `json:"results"`
	}
	if json.Unmarshal(data, &page) != nil || page.Total == nil || *page.Total < 0 || page.Results == nil || w.Size < 1 || w.Number < 0 {
		return 0, false, false
	}
	total := *page.Total
	if w.Number > total/w.Size {
		return total, false, len(page.Results) == 0
	}
	remaining := total - w.Number*w.Size
	expected := min(remaining, w.Size)
	if len(page.Results) != expected {
		return 0, false, false
	}
	return total, remaining > w.Size, true
}
