// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package bound

import (
	"encoding/json"
	"testing"
)

func TestNumericPagePreservesPlatformMetadata(t *testing.T) {
	rows := make([]int, MaxItems+1)
	for i := range rows {
		rows[i] = i
	}
	for _, field := range []string{"results", "data"} {
		payload := map[string]any{field: rows}
		if field == "data" {
			payload["errors"] = []any{}
		}
		raw, _ := json.Marshal(payload)
		opts := PageOptions{CursorParam: "page", ReadOnly: true}
		for part := 0; part < 2; part++ {
			text, ok := NumericPageWithMetadata("GET", raw, opts, map[string]any{"tenant": "fixture"}, field, len(rows), "1:51:scope", "")
			var out struct {
				Data map[string]json.RawMessage
				Meta map[string]any
			}
			if !ok || len(text) > MaxBytes || json.Unmarshal([]byte(text), &out) != nil || out.Meta["tenant"] != "fixture" {
				t.Fatalf("%s slice %d: %s", field, part, text)
			}
			if out.Data["items"] != nil || out.Data["_pp_numeric_next"] != nil || (field == "data" && string(out.Data["errors"]) != "[]") {
				t.Fatalf("vendor shape: %s", text)
			}
			var got []int
			if json.Unmarshal(out.Data[field], &got) != nil || len(got) != []int{MaxItems, 1}[part] || got[0] != part*MaxItems {
				t.Fatalf("rows: %s", text)
			}
			if string(out.Data["has_more"]) != []string{"true", "false"}[part] {
				t.Fatalf("completion: %s", text)
			}
			if part == 0 && json.Unmarshal(out.Data["next_cursor"], &opts.Cursor) != nil {
				t.Fatal(text)
			}
		}
	}
}
