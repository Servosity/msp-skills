// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"microsoft-graph-pp-cli/internal/client"
)

// microsoft-graph handfix (teams-phone-reads-every-page): `phone-numbers list`
// and `teams-users list` answer "which numbers are unassigned" and "who has
// Enterprise Voice", so a first page shown as the whole tenant is a wrong
// answer an MSP acts on. Graph pages numberAssignments with $skip (default
// 500, at most 1,000 per query) and userConfigurations with @odata.nextLink;
// both commands now read to the end of the collection, or fail.

// teamsSkipPageSize is the $top asked of a $skip-paged collection.
const teamsSkipPageSize = "999"

// teamsListRead reads a Teams Phone collection in full from the live API. A
// --dry-run preview and an explicit --data-source local keep the generated
// read path.
func teamsListRead(ctx context.Context, c *client.Client, flags *rootFlags, resourceType, path string, params map[string]string, skipPaged bool, hintWriter io.Writer) (json.RawMessage, DataProvenance, error) {
	if c.IsDryRun() || flags.dataSource == "local" {
		return resolveReadWithStrategyAndResponsePath(ctx, c, flags, "auto", resourceType, true, path, params, nil, "value", hintWriter)
	}
	if topLimit(params) > 0 { // microsoft-graph handfix (top-is-a-limit)
		data, more, err := ListCollection(ctx, c, path, params, nil)
		if err != nil {
			return nil, DataProvenance{}, err
		}
		noteMoreAvailable(flags, hintWriter, more)
		return applyResponsePath(data, "value"), attachFreshness(DataProvenance{Source: "live", MoreAvailable: more}, flags), nil
	}
	read := graphGetAllPages
	if skipPaged {
		read = graphGetAllSkipPages
	}
	items, err := read(ctx, c, path, params)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	data, err := marshalJSONArray(items)
	if err != nil {
		return nil, DataProvenance{}, err
	}
	return data, attachFreshness(DataProvenance{Source: "live"}, flags), nil
}

// graphGetAllSkipPages reads a collection Graph pages with $skip. Each window
// asks for a full page (following any nextLink it carries) and the next one
// starts after what came back, until a window is empty, so a server that caps
// the page below $top still reads to the end. A window that starts with the
// same item as the one before means the server ignored $skip: that is an
// error, never a complete read.
func graphGetAllSkipPages(ctx context.Context, c *client.Client, path string, params map[string]string) ([]json.RawMessage, error) {
	return graphReadSkipWindows(ctx, c, path, params, nil)
}

// graphReadSkipWindows is graphGetAllSkipPages under a read policy (nil, or
// sync's graphRead; see graphReadPages). Under sync's policy every request
// counts toward --max-pages, and a cap that falls before the empty window
// that proves the end stops the read as capped.
func graphReadSkipWindows(ctx context.Context, c *client.Client, path string, params map[string]string, rd *graphRead) ([]json.RawMessage, error) {
	const maxWindows = 10000
	skip := 0
	if s, ok := params["$skip"]; ok {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%s: $skip %q is not a count", path, s)
		}
		skip = n
	}
	var all []json.RawMessage
	var prevFirst json.RawMessage
	for w := 0; w < maxWindows; w++ {
		p := make(map[string]string, len(params)+2)
		for k, v := range params {
			p[k] = v
		}
		if p["$top"] == "" {
			p["$top"] = teamsSkipPageSize
		}
		delete(p, "$skip")
		if skip > 0 {
			p["$skip"] = strconv.Itoa(skip)
		}
		items, err := graphReadPages(ctx, c, path, p, nil, w > 0, rd)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return all, nil
		}
		if prevFirst != nil && bytes.Equal(prevFirst, items[0]) {
			return nil, fmt.Errorf("%s: the page at $skip=%d repeats the one before it; the collection was not read to its end", path, skip)
		}
		prevFirst = items[0]
		all = append(all, items...)
		skip += len(items)
		if rd.isCapped() || rd.capReached() {
			return all, nil
		}
	}
	return nil, fmt.Errorf("%s: more than %d pages; the collection was not read to its end", path, maxWindows)
}

// skipPagedCollections are the Graph collections paged with $skip (no
// @odata.nextLink): GetCollection reads them in $skip windows.
var skipPagedCollections = map[string]bool{
	"/admin/teams/telephoneNumberManagement/numberAssignments": true,
}

// GetCollection is the one live read every list path goes through: the CLI's
// list commands (resolveRead), export, tail and the MCP endpoint tools.
// microsoft-graph handfix (list-reads-every-page, class
// incomplete-read-as-complete): a Graph collection is read to its end
// (every @odata.nextLink through the configured host, or every $skip window
// of a skipPagedCollections path) and returned as one page, or the read
// fails; a first page is never presented as the whole collection. A response
// that is not a paged collection (one resource, a bare array, a dry-run
// preview, a binary body) is returned as the API sent it.
func GetCollection(ctx context.Context, c *client.Client, path string, params, headers map[string]string) (json.RawMessage, error) {
	params = wholeReadParams(path, params)
	if c.IsDryRun() {
		return c.GetWithHeaders(ctx, path, params, headers)
	}
	if skipPagedCollections[path] {
		items, err := graphGetAllSkipPages(ctx, c, path, params)
		if err != nil {
			return nil, err
		}
		return collectionPage(nil, items)
	}
	first, err := c.GetWithHeaders(ctx, path, params, headers)
	if err != nil {
		return nil, err
	}
	var page map[string]json.RawMessage
	if json.Unmarshal(first, &page) != nil {
		return first, nil
	}
	rawNext, paged := page["@odata.nextLink"]
	if !paged {
		return first, nil
	}
	var items []json.RawMessage
	var next string
	if json.Unmarshal(page["value"], &items) != nil || items == nil || json.Unmarshal(rawNext, &next) != nil || next == "" {
		return nil, fmt.Errorf("%s: page 1 carries a nextLink but is not a Graph collection; the collection was not read to its end", path)
	}
	u, err := url.Parse(next)
	if err != nil {
		return nil, fmt.Errorf("%s: page 1 carries a nextLink that does not parse: %w", path, err)
	}
	rest, err := graphReadPages(ctx, c, graphRelPath(u.Path), flattenQuery(u.Query()), headers, true, nil)
	if err != nil {
		return nil, err
	}
	return collectionPage(page, append(items, rest...))
}

// collectionPage is the first page's envelope (minus its nextLink) holding
// every item read.
func collectionPage(page map[string]json.RawMessage, items []json.RawMessage) (json.RawMessage, error) {
	if page == nil {
		page = map[string]json.RawMessage{}
	}
	delete(page, "@odata.nextLink")
	value, err := marshalJSONArray(items)
	if err != nil {
		return nil, err
	}
	page["value"] = value
	return json.Marshal(page)
}

// graphMaxPage is the largest $top a limited read asks of Graph in one page.
const graphMaxPage = 999

// limitedPageMax holds the collections that refuse a page of graphMaxPage:
// /security/incidents answers a $top above 50 with HTTP 400.
var limitedPageMax = map[string]int{"/security/incidents": 50}

// topDropsNextLink are the collections that support $skip and answer a request
// carrying $top without an @odata.nextLink even when more exist. A limited
// read goes on in $skip windows there, as in skipPagedCollections.
// Observed: https://github.com/microsoftgraph/microsoft-graph-docs-contrib/pull/10070
var topDropsNextLink = map[string]bool{
	"/security/alerts_v2": true,
	"/security/incidents": true,
}

// topLimit is the number of items a list read was asked to stop at: the $top
// its caller passed, or 0 for no limit.
func topLimit(params map[string]string) int {
	n, err := strconv.Atoi(params["$top"])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// wholeReadParams are the parameters of a read that goes to the collection's
// end. Where $top would drop the nextLink the page size is left to Graph, or
// the first page would pass for the whole collection.
func wholeReadParams(path string, params map[string]string) map[string]string {
	if _, sized := params["$top"]; !sized || !topDropsNextLink[path] {
		return params
	}
	params = maps.Clone(params)
	delete(params, "$top")
	return params
}

// itemID is an item's id, or "" when --properties left it out. Two items are
// one record only when their ids agree: projected rows of different records
// can be equal text ({"status":"active"}).
func itemID(item json.RawMessage) string {
	var v struct{ ID string }
	if json.Unmarshal(item, &v) != nil {
		return ""
	}
	return v.ID
}

// ListCollection is the read behind every list command and MCP list tool.
// microsoft-graph handfix (top-is-a-limit, #799): $top is how many items the
// caller wants, so the read stops there instead of walking the rest of the
// collection in pages of that size (three messages of a 6,096-message mailbox
// took 2,032 requests). more reports that the collection holds more than was
// returned, and the page then carries "more_available": true, so a limited
// read is never presented as the whole collection. Without $top it is
// GetCollection. export and tail call GetCollection: their $top is a page size.
func ListCollection(ctx context.Context, c *client.Client, path string, params, headers map[string]string) (_ json.RawMessage, more bool, _ error) {
	limit := topLimit(params)
	if limit == 0 {
		data, err := GetCollection(ctx, c, path, params, headers)
		return data, false, err
	}
	const maxPages = 10000
	windowed := skipPagedCollections[path] || topDropsNextLink[path]
	size := graphMaxPage
	if m := limitedPageMax[path]; m > 0 {
		size = m
	}
	if limit < size {
		size = limit + 1 // one item past the limit shows that more exist, nextLink or not
	}
	start := 0
	if s, ok := params["$skip"]; ok && windowed {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return nil, false, fmt.Errorf("%s: $skip %q is not a count", path, s)
		}
		start = n
	}
	// The id tells a repeated page from rows that look alike, so a $select
	// that leaves it out asks for it, and it is taken out of the answer.
	sel, addedID := params["$select"], false
	if windowed && sel != "" && !slices.ContainsFunc(strings.Split(sel, ","), func(f string) bool {
		f = strings.TrimSpace(f)
		return f == "*" || strings.EqualFold(f, "id")
	}) {
		sel, addedID = sel+",id", true
	}
	window := func(read int) map[string]string { // the request for what follows the items read so far
		p := maps.Clone(params)
		if addedID {
			p["$select"] = sel
		}
		p["$top"] = strconv.Itoa(size)
		if read > 0 {
			p["$skip"] = strconv.Itoa(start + read)
		}
		return p
	}
	if c.IsDryRun() { // the first request a real read would send
		data, err := c.GetWithHeaders(ctx, path, window(0), headers)
		return data, false, err
	}
	curPath, curParams := path, window(0)
	var envelope map[string]json.RawMessage
	items := []json.RawMessage{}
	prevFirst := ""
	followed := map[string]bool{}
	windowStart := 0 // items read before the current $skip window
	for n := 1; ; n++ {
		if n > maxPages {
			return nil, false, fmt.Errorf("%s: more than %d pages before %d items", path, maxPages, limit)
		}
		data, err := c.GetWithHeaders(ctx, curPath, curParams, headers)
		if err != nil {
			return nil, false, err
		}
		var page map[string]json.RawMessage
		var value []json.RawMessage
		if json.Unmarshal(data, &page) != nil || json.Unmarshal(page["value"], &value) != nil || value == nil {
			if _, paged := page["@odata.nextLink"]; n == 1 && !skipPagedCollections[path] && !paged {
				return data, false, nil // not a paged collection: as the API sent it
			}
			return nil, false, fmt.Errorf("%s: page %d is not a Graph collection (no value array)", path, n)
		}
		if n == 1 {
			envelope = page
		}
		// Before the limit counts it: a server that ignores $skip sends the
		// same items again, and they are not more of the collection. A window's
		// first item is compared, on whichever of its pages that is.
		if windowed && len(items) == windowStart && len(value) > 0 {
			first := itemID(value[0])
			if first != "" && first == prevFirst {
				return nil, false, fmt.Errorf("%s: the page at $skip=%d repeats the one before it", path, start+len(items))
			}
			prevFirst = first
		}
		items = append(items, value...)
		next := ""
		if raw, ok := page["@odata.nextLink"]; ok {
			if json.Unmarshal(raw, &next) != nil || next == "" {
				return nil, false, fmt.Errorf("%s: page %d carries an @odata.nextLink that is not a link", path, n)
			}
		}
		if len(items) > limit { // a nextLink is no proof: it can lead to an empty page
			items, more = items[:limit], true
			break
		}
		if next != "" {
			if followed[next] {
				return nil, false, fmt.Errorf("%s: page %d's @odata.nextLink names a page already read; the collection was not read to its end", path, n)
			}
			followed[next] = true
			u, err := url.Parse(next)
			if err != nil {
				return nil, false, fmt.Errorf("%s: page %d carries a nextLink that does not parse: %w", path, n, err)
			}
			curPath, curParams = graphRelPath(u.Path), flattenQuery(u.Query())
			continue
		}
		if !windowed || len(items) == windowStart {
			break // the collection ended, or an empty window proved that it did
		}
		curPath, curParams, windowStart = path, window(len(items)), len(items)
	}
	if addedID {
		for i, item := range items {
			var row map[string]json.RawMessage
			if json.Unmarshal(item, &row) != nil || row == nil {
				continue
			}
			delete(row, "id")
			b, err := json.Marshal(row)
			if err != nil {
				return nil, false, err
			}
			items[i] = b
		}
	}
	if more {
		envelope["more_available"] = json.RawMessage("true")
	}
	out, err := collectionPage(envelope, items)
	return out, more, err
}

// noteMoreAvailable tells a person reading a table, CSV or plain output that
// --top stopped the read. JSON output says it in meta.more_available instead.
func noteMoreAvailable(flags *rootFlags, w io.Writer, more bool) {
	if !more || w == nil || flags.asJSON || !(flags.csv || flags.plain || flags.quiet || isTerminal(os.Stdout)) {
		return
	}
	fmt.Fprintln(w, "note: --top stopped the read and more are available; raise --top, or leave it out to read everything")
}
