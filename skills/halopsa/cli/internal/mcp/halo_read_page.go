// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"halopsa-pp-cli/internal/cli"
	"halopsa-pp-cli/internal/mcp/bound"
)

const (
	haloUnpagedNote = "Halo can cut this list short and report the shorter length as record_count. To read every page, call again with pageinate=true and page_no=1."
	haloCursorNote  = "This page was cut to fit. Pass next_cursor back as params." + bound.LocalPageCursorParam + " to read the rest of it."
)

// haloReadPage renders a Halo list whose response reports its own total.
// Hand-wired (handfixes.json: halo-mcp-read-reports-more-pages).
//
// Halo pages by number and sends no has_more, so bound.LocalReadPage, which only
// knows whether rows of this response are left, answered has_more=false on page
// one of many (#795). ok is false when the response reports no total.
func haloReadPage(ep *codeOrchEndpoint, path string, query map[string]string, data json.RawMessage, cursor string, metadata any) (string, bool) {
	var body map[string]json.RawMessage
	if json.Unmarshal(data, &body) != nil {
		return "", false
	}
	total := haloInt(body["record_count"])
	if total <= 0 || body["has_more"] != nil || body["next_cursor"] != nil {
		return "", false
	}

	page := haloRequestedPage(path, query)
	rowsKey, rows, arrays := haloRows(ep, body)
	// Halo can return fewer rows than page_size on every page (/Asset always
	// returns 50), so page_size does not say how many rows came before this page.
	// The rows of this page do, except on a shorter last page: the walk then ends
	// one request later, on an empty page.
	width := rows
	if rowsKey == "" {
		width = haloInt(body["page_size"])
	}
	more := width > 0 && max(page, 1)*width < total
	if page == 0 {
		// A page number here would send the caller back to this same page.
		body["paging_note"], _ = json.Marshal(haloUnpagedNote)
	} else if more {
		body["next_page_no"], _ = json.Marshal(page + 1)
	}

	addedNote := false
	render := func(data json.RawMessage) string { return bound.LocalReadPage(data, cursor, metadata) }
	if rowsKey != "" && arrays > 1 {
		// LocalReadPage cannot cut a page that holds more than one array.
		if body["note"] == nil {
			body["note"], _ = json.Marshal(haloCursorNote)
			addedNote = true
		}
		render = func(data json.RawMessage) string {
			return bound.EndpointPageWithMetadata("GET", data, bound.PageOptions{Cursor: cursor, ReadOnly: true}, metadata,
				bound.ReadPageSource{CollectionField: rowsKey})
		}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return "", false
	}
	text := render(data)

	var out map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &out) != nil {
		return text, true
	}
	target := out
	if metadata != nil {
		target = nil
		if json.Unmarshal(out["data"], &target) != nil {
			return text, true
		}
	}
	switch {
	case target["has_more"] == nil:
		// A preview of a response that does not fit. It offers no way to continue.
		return text, true
	case target["next_cursor"] != nil:
		// Rows of this page are left. Offering the next page here would skip them.
		delete(target, "next_page_no")
	default:
		if addedNote {
			delete(target, "note")
		}
		if more {
			target["has_more"] = json.RawMessage("true")
		}
	}
	if metadata != nil {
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

// haloRequestedPage is the page number the request asked for, or 0 when Halo did
// not page. Halo needs pageinate=true and an explicit page_no; without either it
// returns a short default page and reports that length as the total. Parameters
// the endpoint declares are already in the path; the others are in query.
func haloRequestedPage(path string, query map[string]string) int {
	declared := url.Values{}
	if u, err := url.Parse(path); err == nil {
		declared = u.Query()
	}
	param := func(name string) string {
		if value := query[name]; value != "" {
			return value
		}
		return declared.Get(name)
	}
	page, err := strconv.Atoi(param("page_no"))
	if err != nil || page < 1 || !strings.EqualFold(param("pageinate"), "true") {
		return 0
	}
	return page
}

// haloRows finds the array that holds the rows and counts it. key is "" when the
// response has several arrays and none is known to be the rows.
func haloRows(ep *codeOrchEndpoint, body map[string]json.RawMessage) (key string, rows, arrays int) {
	known := ""
	if ep != nil {
		// invoice.list is the resource invoice, invoice.list-lines is invoice-lines.
		known = cli.HaloListRowsKey(strings.Replace(ep.ID, ".list", "", 1))
	}
	if raw, ok := body[known]; ok && string(raw) == "null" {
		return known, 0, 1
	}
	sole, soleRows := "", 0
	for name, raw := range body {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil || items == nil {
			continue
		}
		arrays++
		sole, soleRows = name, len(items)
		if name == known {
			key, rows = name, len(items)
		}
	}
	if key == "" && arrays == 1 {
		return sole, soleRows, arrays
	}
	return key, rows, arrays
}

func haloInt(raw json.RawMessage) int {
	var n int
	if json.Unmarshal(raw, &n) != nil {
		return 0
	}
	return n
}
