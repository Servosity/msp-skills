// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMetadataPageTraversal(t *testing.T) {
	type row struct {
		ID   int64
		Text string
	}
	for _, typed := range []bool{false, true} {
		for _, shape := range []string{"bare", "single", "two arrays", "control collision"} {
			for _, size := range []int{4, 7} {
				rows := make([]row, size)
				for i := range rows {
					rows[i] = row{9007199254740993 + int64(i), strings.Repeat("x", MaxBytes*22/100)}
				}
				field := "items"
				var data any = rows
				if shape != "bare" {
					obj := map[string]any{"returned_count": 42, "count": 99, "label": "vendor", "_pp_truncated": false}
					if shape == "single" {
						field = "records"
					} else {
						obj["tags"] = []string{"blue"}
					}
					if shape == "control collision" {
						obj["next_cursor"] = "vendor-owned"
					}
					obj[field] = rows
					data = obj
				}
				raw, _ := json.Marshal(data)
				meta := map[string]string{"source": strings.Repeat("m", MaxBytes/5)}
				cursor, offset := "", 0
				pages := 0
				for {
					pages++
					if pages > size {
						t.Fatalf("%s: traversal failed to terminate", shape)
					}
					var text string
					if typed {
						text = EndpointPageWithMetadata("GET", raw, PageOptions{Cursor: cursor, CursorParam: "page", RequestCursor: "api-page"}, meta)
					} else {
						text = LocalReadPage(raw, cursor, meta)
					}
					var result struct {
						Data map[string]json.RawMessage
						Meta map[string]json.RawMessage
					}
					if err := json.Unmarshal([]byte(text), &result); err != nil || len(text) > MaxBytes {
						t.Fatalf("invalid bounded response: %v", err)
					}
					var source string
					_ = json.Unmarshal(result.Meta["source"], &source)
					if source != meta["source"] {
						t.Fatal("lost platform metadata")
					}
					cursor = ""
					if c := result.Data["next_cursor"]; c != nil {
						if err := json.Unmarshal(c, &cursor); err != nil {
							t.Fatal(err)
						}
					}
					obj := result.Data
					if shape == "control collision" {
						if err := json.Unmarshal(result.Data["result"], &obj); err != nil {
							t.Fatal(err)
						}
						if string(obj["next_cursor"]) != `"vendor-owned"` {
							t.Fatal("lost vendor cursor")
						}
					}
					if shape != "bare" && (string(obj["returned_count"]) != "42" || string(obj["count"]) != "99" || string(obj["label"]) != `"vendor"` || string(obj["_pp_truncated"]) != "false") {
						t.Fatalf("%s: lost vendor metadata", shape)
					}
					if (shape == "two arrays" || shape == "control collision") && string(obj["tags"]) != `["blue"]` {
						t.Fatal("lost sibling array")
					}
					var got []row
					if err := json.Unmarshal(obj[field], &got); err != nil || len(got) == 0 {
						t.Fatalf("empty page: %v", err)
					}
					for _, r := range got {
						if offset >= size || r != rows[offset] {
							t.Fatalf("%s: wrong row at %d", shape, offset)
						}
						offset++
					}
					if (cursor != "") != (offset < size) {
						t.Fatalf("%s: incorrect termination at %d", shape, offset)
					}
					if cursor == "" {
						break
					}
					state, err := decodeEndpointCursor(cursor)
					if err != nil || state.Offset != offset || typed && state.UpstreamCursor != "api-page" {
						t.Fatalf("bad resume state %+v: %v", state, err)
					}
				}
				if pages < 2 {
					t.Fatal("byte limit did not exercise a resume")
				}
			}
		}
	}
}

func TestMetadataPageAmbiguousCollection(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"left": []string{strings.Repeat("x", MaxBytes/2)}, "right": []string{strings.Repeat("y", MaxBytes/2)}})
	text := LocalReadPage(raw, "", map[string]string{"source": "fixture"})
	var out struct {
		Data struct {
			Resumable *bool
			Next      string `json:"next_cursor"`
		}
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil || out.Data.Resumable == nil || *out.Data.Resumable || out.Data.Next != "" {
		t.Fatalf("ambiguous wrapper advertised a continuation: %v", err)
	}
}

func TestMetadataPageKeepsEmptyArray(t *testing.T) {
	text := LocalReadPage(json.RawMessage(`{"items":[],"returned_count":42}`), "", nil)
	var page map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &page); err != nil || string(page["items"]) != "[]" || string(page["returned_count"]) != "42" || page["next_cursor"] != nil {
		t.Fatalf("empty list or vendor count changed: %s", text)
	}
}

func TestMetadataPageCompleteAndOpaqueContinuation(t *testing.T) {
	opts := PageOptions{CursorParam: "after", NextCursorPath: "paging.next", ReadOnly: true}
	var local struct{ Data map[string]json.RawMessage }
	if err := json.Unmarshal([]byte(LocalReadPage(json.RawMessage(`{"records":["a","b"]}`), "", map[string]any{})), &local); err != nil || string(local.Data["count"]) != "2" || string(local.Data["returned_count"]) != "2" {
		t.Fatal("missing complete local count")
	}
	for _, method := range []string{"GET", "POST"} {
		var out struct{ Data map[string]json.RawMessage }
		text := EndpointPageWithMetadata(method, json.RawMessage(`{"records":["a","b"]}`), opts, map[string]any{})
		if err := json.Unmarshal([]byte(text), &out); err != nil || string(out.Data["count"]) != "2" || string(out.Data["returned_count"]) != "2" {
			t.Fatalf("%s complete count: %s", method, text)
		}
		text = EndpointPageWithMetadata(method, json.RawMessage(`{"records":["a"],"tags":["blue"],"paging":{"next":"vendor2"},"returned_count":42}`), opts, map[string]any{})
		out.Data = nil
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatal(err)
		}
		var next string
		if err := json.Unmarshal(out.Data["next_cursor"], &next); err != nil {
			t.Fatal(err)
		}
		upstream, err := UpstreamCursor(next)
		if err != nil || upstream != "vendor2" || next == upstream || string(out.Data["returned_count"]) != "42" || string(out.Data["tags"]) != `["blue"]` {
			t.Fatalf("%s opaque continuation: %s", method, text)
		}
	}
}

func TestMetadataPageNumericSourceTraversal(t *testing.T) {
	for _, field := range []string{"results", "data"} {
		for _, total := range []int{52, 102} {
			cursor, seen := "", 0
			for step := 0; step < 5; step++ {
				current := "0:51:scope"
				start := 0
				if value, err := UpstreamCursor(cursor); err != nil {
					t.Fatal(err)
				} else if value == "51:51:scope" {
					current = value
					start = 51
				} else if value != "" && value != current {
					t.Fatal("unrecognized vendor cursor", value)
				}
				n := min(51, total-start)
				rows := make([]int, n)
				for i := range rows {
					rows[i] = start + i
				}
				wrapper := map[string]any{field: rows}
				if field == "results" {
					wrapper["totalCount"] = total
				} else {
					wrapper["errors"] = []string{}
					wrapper["meta"] = map[string]any{"pagingInfo": map[string]int{"total": total, "count": n, "offset": start}}
				}
				data, _ := json.Marshal(wrapper)
				next := ""
				if start+n < total {
					next = "51:51:scope"
				}
				source := ReadPageSource{CollectionField: field, Total: &total, CurrentCursor: current, NextCursor: next}
				text := EndpointPageWithMetadata("GET", data, PageOptions{ReadOnly: true, Cursor: cursor}, map[string]any{"source": "fixture"}, source)
				var result struct{ Data map[string]json.RawMessage }
				if err := json.Unmarshal([]byte(text), &result); err != nil {
					t.Fatal(err)
				}
				var got []int
				if err := json.Unmarshal(result.Data[field], &got); err != nil || len(got) == 0 {
					t.Fatal("missing selected collection", err)
				}
				for _, id := range got {
					if id != seen {
						t.Fatalf("expected row %d, got %d", seen, id)
					}
					seen++
				}
				var count int
				if json.Unmarshal(result.Data["count"], &count) != nil || count != total {
					t.Fatal("lost total")
				}
				for k, v := range wrapper {
					if k != field {
						b, _ := json.Marshal(v)
						if string(result.Data[k]) != string(b) {
							t.Fatal("lost vendor field", k)
						}
					}
				}
				cursor = ""
				if b := result.Data["next_cursor"]; b != nil {
					if err := json.Unmarshal(b, &cursor); err != nil {
						t.Fatal(err)
					}
				}
				var more bool
				if json.Unmarshal(result.Data["has_more"], &more) != nil || more != (cursor != "") || more != (seen < total) {
					t.Fatal("incorrect continuation at row", seen)
				}
				if cursor == "" {
					break
				}
			}
			if cursor != "" || seen != total {
				t.Fatalf("incomplete traversal: %d/%d", seen, total)
			}
		}
	}
}

func TestMetadataPageExternalSourceTraversal(t *testing.T) {
	for _, field := range []string{"cursor", "next_cursor"} {
		t.Run(field, func(t *testing.T) { testExternalSourceTraversal(t, field) })
	}
}

func testExternalSourceTraversal(t *testing.T, field string) {
	t.Helper()
	localCursor, start, seen := "", 0, 0
	for call := 0; call < 4; call++ {
		rows := make([]int, 51)
		for i := range rows {
			rows[i] = start + i
		}
		vendor := map[string]any{"results": rows, "has_more": start == 0}
		source := ReadPageSource{CollectionField: "results", CurrentCursor: "first"}
		if start == 0 {
			vendor[field] = 51
			source.NextCursor = "second"
		} else {
			source.CurrentCursor = "second"
		}
		raw, _ := json.Marshal(vendor)
		opts := PageOptions{ReadOnly: true, Cursor: localCursor, ExternalContinuation: true, NextCursorPath: field}
		text := EndpointPageWithMetadata("POST", raw, opts, map[string]any{"fixture": true}, source)
		var out struct {
			Meta map[string]json.RawMessage
			Data struct {
				More   *bool  `json:"has_more"`
				Local  string `json:"next_cursor"`
				Result struct {
					IDs        []int `json:"results"`
					Cursor     *int  `json:"cursor"`
					NextCursor *int  `json:"next_cursor"`
					More       *bool `json:"has_more"`
				}
			}
		}
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatal(err)
		}
		page := out.Data
		if page.Result.More == nil || *page.Result.More != (start == 0) || len(page.Result.IDs) == 0 {
			t.Fatal("lost native page metadata or rows", call)
		}
		for _, id := range page.Result.IDs {
			if id != seen {
				t.Fatalf("got %d, want %d", id, seen)
			}
			seen++
		}
		if page.More == nil || *page.More != (seen < 102) {
			t.Fatal("wrong continuation at row", seen)
		}
		externalCursor := page.Result.Cursor
		if field == "next_cursor" {
			externalCursor = page.Result.NextCursor
		}
		localCursor = page.Local
		limited := localCursor != ""
		if limited != (string(out.Meta["truncated"]) == "true") || limited != (out.Meta["truncation_reasons"] != nil) {
			t.Fatal("incorrect output-limit metadata", call)
		}
		switch {
		case localCursor != "":
			upstream, err := UpstreamCursor(localCursor)
			if err != nil || upstream != source.CurrentCursor || externalCursor != nil {
				t.Fatal("local replay did not retain the current source page", call)
			}
		case externalCursor != nil:
			if *externalCursor != 51 || seen != 51 || start != 0 {
				t.Fatal("wrong external cursor", call)
			}
			start = *externalCursor
		case seen != 102 || call != 3:
			t.Fatal("premature exhaustion", call)
		}
	}
	if seen != 102 || localCursor != "" {
		t.Fatal("incomplete traversal", seen)
	}
}

func TestMetadataPageCompleteVendorPageIsNotOutputLoss(t *testing.T) {
	for _, raw := range []string{
		`{"results":[1],"cursor":"vendor2"}`,
		`{"records":[1],"tags":["blue"],"cursor":"vendor2"}`,
	} {
		for _, external := range []bool{false, true} {
			opts := PageOptions{ReadOnly: true, NextCursorPath: "cursor", CursorParam: "after", ExternalContinuation: external}
			text := EndpointPageWithMetadata("GET", json.RawMessage(raw), opts, map[string]string{"origin": "fixture"})
			var out struct {
				Meta map[string]json.RawMessage
				Data map[string]json.RawMessage
			}
			if err := json.Unmarshal([]byte(text), &out); err != nil {
				t.Fatal(err)
			}
			if len(out.Meta) != 1 || string(out.Meta["origin"]) != `"fixture"` || out.Data["truncated"] != nil {
				t.Fatal("complete vendor page acquired an output-limit reason", text)
			}
			if string(out.Data["has_more"]) != "true" || string(out.Data["cursor"]) != `"vendor2"` || (out.Data["next_cursor"] == nil) != external {
				t.Fatal("wrong vendor boundary continuation", text)
			}
		}
	}
	raw, _ := json.Marshal([]string{strings.Repeat("x", 2*MaxBytes)})
	text := LocalReadPage(raw, "", map[string]string{"origin": "fixture"})
	var preview struct {
		Data map[string]json.RawMessage
		Meta map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(text), &preview); err != nil || preview.Data["item_preview"] == nil ||
		preview.Data["next_cursor"] != nil || string(preview.Meta["truncated"]) != "true" || preview.Meta["truncation_reasons"] == nil {
		t.Fatal("an oversized terminal row must report its preview even at exhaustion")
	}
}

func TestMetadataPageAmbiguousVendorAvailability(t *testing.T) {
	for _, available := range []bool{false, true} {
		for _, external := range []bool{false, true} {
			payload := map[string]any{
				"records": []int{1}, "tags": []int{2}, "has_more": !available,
				"paging": map[string]bool{"ready": available},
			}
			if available {
				payload["next_cursor"] = "vendor-next"
			}
			raw, _ := json.Marshal(payload)
			opts := PageOptions{CursorParam: "after", NextCursorPath: "next_cursor", HasMoreField: "paging.ready", ExternalContinuation: external}
			text := EndpointPageWithMetadata("GET", raw, opts, map[string]bool{"truncated": false})
			var out struct {
				Data struct {
					More   *bool  `json:"has_more"`
					Next   string `json:"next_cursor"`
					Result map[string]json.RawMessage
				}
				Meta map[string]json.RawMessage
			}
			if err := json.Unmarshal([]byte(text), &out); err != nil {
				t.Fatal(err)
			}
			if out.Data.More == nil || *out.Data.More != available || (out.Data.Next != "") != (available && !external) {
				t.Fatal("wrong outer continuation", text)
			}
			vendor := out.Data.Result
			var vendorMore bool
			if json.Unmarshal(vendor["has_more"], &vendorMore) != nil || vendorMore == available ||
				string(vendor["records"]) != "[1]" || string(vendor["tags"]) != "[2]" ||
				(string(vendor["next_cursor"]) == `"vendor-next"`) != available {
				t.Fatal("lost vendor fields", text)
			}
			if string(out.Meta["truncated"]) != "false" || out.Meta["truncation_reasons"] != nil {
				t.Fatal("complete vendor page reported output loss", text)
			}
		}
	}
}

func TestMetadataPageCursorScalar(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`"00012"`, "00012"}, {"2", "2"}, {"900719925474099311111", "900719925474099311111"},
		{"0", "0"}, {"-3.12e+15", "-3.12e+15"}, {"null", ""}, {"false", ""}, {"{}", ""}, {"[]", ""},
	} {
		obj := map[string]json.RawMessage{"meta": json.RawMessage(`{"after":` + tc.raw + `}`)}
		if got := readPageCursorValue(obj, "meta.after"); got != tc.want {
			t.Errorf("token %s became %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestMetadataPageDefersConfiguredCursor(t *testing.T) {
	rows := make([]int, MaxItems+1)
	for _, raw := range []string{`"0012"`, "9007199254740993", "1.200e+2"} {
		data, _ := json.Marshal(map[string]any{"rows": rows, "paging": map[string]any{"after": json.RawMessage(raw), "label": "fixture"}})
		opts := PageOptions{CursorParam: "after", NextCursorPath: "paging.after", ReadOnly: true}
		for call := 0; call < 2; call++ {
			var page struct {
				Rows   []int
				Next   string `json:"next_cursor"`
				Paging map[string]json.RawMessage
			}
			text := EndpointPageWithMetadata("GET", data, opts, nil)
			if json.Unmarshal([]byte(text), &page) != nil || string(page.Paging["label"]) != `"fixture"` || page.Next == "" {
				t.Fatal("missing bounded continuation or vendor field")
			}
			if call == 0 {
				if page.Paging["after"] != nil || len(page.Rows) != MaxItems {
					t.Fatal("early vendor continuation")
				}
			} else {
				up, err := UpstreamCursor(page.Next)
				if err != nil || up != strings.Trim(raw, `"`) || string(page.Paging["after"]) != raw || len(page.Rows) != 1 {
					t.Fatal("incorrect final handoff", raw, up, err)
				}
			}
			opts.Cursor = page.Next
		}
	}
}

func TestMetadataPagePreservesAbsentVendorCursor(t *testing.T) {
	for _, parent := range []string{"null", "{}", `{"label":"terminal"}`, `{"after":null}`} {
		rows := make([]int, MaxItems+1)
		data, err := json.Marshal(map[string]any{"rows": rows, "paging": json.RawMessage(parent)})
		if err != nil {
			t.Fatal(err)
		}
		opts := PageOptions{CursorParam: "after", NextCursorPath: "paging.after", ReadOnly: true}
		for i, wantRows := range []int{MaxItems, 1} {
			var page struct {
				Paging json.RawMessage
				Rows   []int
				Next   string `json:"next_cursor"`
			}
			if err := json.Unmarshal([]byte(EndpointPageWithMetadata("GET", data, opts, nil)), &page); err != nil {
				t.Fatal(err)
			}
			if string(page.Paging) != parent || len(page.Rows) != wantRows || (page.Next != "") != (i == 0) {
				t.Fatalf("slice %d of paging=%s: got paging=%s, rows=%d, next=%q", i, parent, page.Paging, len(page.Rows), page.Next)
			}
			opts.Cursor = page.Next
		}
	}
}
