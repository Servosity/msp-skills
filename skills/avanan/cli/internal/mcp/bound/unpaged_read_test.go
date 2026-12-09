// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestUnpagedReadContinuesAfterBudget(t *testing.T) {
	items := make([]json.Number, MaxItems+2)
	for i := range items {
		items[i] = json.Number(strconv.FormatInt(9007199254740993+int64(i), 10))
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	cursor := ""
	for offset := 0; offset < len(items); {
		result := WithMetadata(EndpointLocalPageResponse("GET", data, cursor), map[string]any{"source": "fixture"})
		var response struct {
			Data struct {
				Items []json.Number
				Next  string `json:"next_cursor"`
			}
		}
		if err := json.Unmarshal([]byte(result), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Data.Items) == 0 || len(response.Data.Items) > MaxItems {
			t.Fatalf("unexpected page length %d", len(response.Data.Items))
		}
		for _, item := range response.Data.Items {
			if offset >= len(items) || item != items[offset] {
				t.Fatalf("unexpected item %s at %d", item, offset)
			}
			offset++
		}
		cursor = response.Data.Next
		if (cursor != "") != (offset < len(items)) {
			t.Fatalf("continuation disagrees with item count at %d", offset)
		}
	}
}

func TestLocalMetadataKeepsTerminalSliceResumable(t *testing.T) {
	type row struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	for _, size := range []int{4, 7} {
		for _, wrapped := range []bool{false, true} {
			rows := make([]row, size)
			for i := range rows {
				rows[i] = row{9007199254740993 + int64(i), strings.Repeat("x", MaxBytes*22/100)}
			}
			var payload any = rows
			if wrapped {
				payload = map[string]any{"records": rows, "label": "fixture"}
			}
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			meta := map[string]string{"source": strings.Repeat("m", MaxBytes/5)}
			offset, cursor, refit := 0, "", false
			for offset < size {
				plain := EndpointLocalPageResponse("GET", raw, cursor)
				var plainPage struct {
					Next string `json:"next_cursor"`
				}
				if err := json.Unmarshal([]byte(plain), &plainPage); err != nil {
					t.Fatal(err)
				}
				text := WithLocalPageMetadata(plain, meta, cursor)
				if len(text) > MaxBytes {
					t.Fatal("page with metadata exceeds budget")
				}
				var page struct {
					Data struct {
						Items   []row  `json:"items"`
						Records []row  `json:"records"`
						Next    string `json:"next_cursor"`
					}
					Meta struct {
						Source string `json:"source"`
					}
				}
				if err := json.Unmarshal([]byte(text), &page); err != nil {
					t.Fatal(err)
				}
				got := page.Data.Items
				if wrapped {
					got = page.Data.Records
				}
				if len(got) == 0 || page.Meta.Source != meta["source"] {
					t.Fatal("no progress or lost metadata")
				}
				if plainPage.Next == "" && page.Data.Next != "" && (size == 4 || offset > 0) {
					refit = true
				}
				for _, item := range got {
					if offset >= size || item != rows[offset] {
						t.Fatalf("size %d, wrapped %v: wrong record at offset %d", size, wrapped, offset)
					}
					offset++
				}
				cursor = page.Data.Next
				if (cursor != "") != (offset < size) {
					t.Fatalf("size %d: unexpected continuation at %d", size, offset)
				}
			}
			if !refit {
				t.Fatalf("size %d, wrapped %v: terminal slice never needed refitting", size, wrapped)
			}
		}
	}
}
