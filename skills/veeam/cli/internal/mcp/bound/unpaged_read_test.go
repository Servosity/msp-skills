// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"strconv"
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
