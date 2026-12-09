// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

func declaredSyncCount(data json.RawMessage) (int, bool, bool) {
	var page struct {
		Data  json.RawMessage `json:"data"`
		Links struct {
			Next *string `json:"next"`
		} `json:"links"`
		Meta struct {
			Paging struct {
				Total int     `json:"total"`
				Next  *string `json:"nextCursor"`
			} `json:"paging"`
		} `json:"meta"`
	}
	ok := json.Unmarshal(data, &page) == nil && isJSONArray(page.Data)
	end := (page.Links.Next == nil || *page.Links.Next == "") && (page.Meta.Paging.Next == nil || *page.Meta.Paging.Next == "")
	return page.Meta.Paging.Total, end, ok
}
