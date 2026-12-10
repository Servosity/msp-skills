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
