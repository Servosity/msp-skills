// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"net/url"
	"strings"

	"halopsa-pp-cli/internal/mcp/bound"
)

const haloUnpagedNote = "Halo can cut this list short and report the shorter length as record_count. To read every page, call again with pageinate=true and page_no=1."

// haloReadPage renders a Halo list whose response reports its own total.
// Hand-wired (handfixes.json: halo-mcp-read-reports-more-pages).
//
// Halo pages by number and sends no has_more, so bound.LocalReadPage, which only
// knows whether rows of this response are left, answered has_more=false on page
// one of many (#795). ok is false when the response reports no total.
func haloReadPage(data json.RawMessage, cursor string, metadata any, paged bool) (string, bool) {
	var body map[string]json.RawMessage
	if json.Unmarshal(data, &body) != nil {
		return "", false
	}
	number := func(key string) (n int) {
		if json.Unmarshal(body[key], &n) != nil {
			return 0
		}
		return n
	}
	total := number("record_count")
	if total <= 0 || body["has_more"] != nil || body["next_cursor"] != nil {
		return "", false
	}

	page := max(number("page_no"), 1)
	read := page * number("page_size")
	if rows, ok := haloSoleArrayLen(body); ok {
		// Halo can return fewer rows than page_size asked for.
		read = (page-1)*number("page_size") + rows
		if rows == 0 {
			read = total
		}
	}
	more := read > 0 && read < total
	switch {
	case !paged:
		// Halo ignores page_no without pageinate=true, so a next page number
		// here would return this page again.
		body["paging_note"], _ = json.Marshal(haloUnpagedNote)
	case more:
		body["next_page_no"], _ = json.Marshal(page + 1)
	default:
		return "", false
	}
	data, err := json.Marshal(body)
	if err != nil {
		return "", false
	}
	text := bound.LocalReadPage(data, cursor, metadata)
	if !more {
		return text, true
	}

	var out map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &out) != nil {
		return text, true
	}
	target, wrapped := out, metadata != nil
	if wrapped {
		target = nil
		if json.Unmarshal(out["data"], &target) != nil {
			return text, true
		}
	}
	switch {
	case target["has_more"] == nil:
		// A preview of a page that does not fit. It offers no way to continue.
		return text, true
	case target["next_cursor"] != nil:
		// Rows of this page are left. Offering the next page here would skip them.
		delete(target, "next_page_no")
	default:
		target["has_more"] = json.RawMessage("true")
	}
	if wrapped {
		if out["data"], err = json.Marshal(target); err != nil {
			return text, true
		}
	}
	fixed, err := json.Marshal(out)
	if err != nil {
		return text, true
	}
	return string(fixed), true
}

// haloPaged reports whether the request asked Halo to page. Parameters the
// endpoint declares are already in the path; the others are in query.
func haloPaged(path string, query map[string]string) bool {
	value := query["pageinate"]
	if u, err := url.Parse(path); value == "" && err == nil {
		value = u.Query().Get("pageinate")
	}
	return strings.EqualFold(value, "true")
}

// haloSoleArrayLen counts the rows when exactly one field is an array. With more
// than one, the response does not say which of them holds the rows.
func haloSoleArrayLen(body map[string]json.RawMessage) (int, bool) {
	found, n := 0, 0
	for _, raw := range body {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) == nil && items != nil {
			found, n = found+1, len(items)
		}
	}
	return n, found == 1
}
