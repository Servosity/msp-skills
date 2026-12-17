// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package pax8blackbox

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// Exercise the ten GET responses whose Partner API schema contains both content and page.
func TestCLINumberedRouteContinuation(t *testing.T) {
	const summary = "f5e4cefe-09ff-46a0-b3b0-4f392cfae44c"
	const product = "fae7999f-2296-4ca6-baf0-26f8bbc0da8c"
	const date = "2026-01-01"
	usagePath := "/usage-summaries/" + summary + "/usage-lines"
	lists := allLists(3)
	lists[usagePath] = rowsOf("u", 3, "")
	api := newPagedAPI(t, lists)
	env := newEnv(t, api.sv, false).store(t)
	commands := append(allCommands(), []string{"usage-summaries", "usage-lines", "find", summary, "--usage-date", date, "--product-id", product})
	for _, command := range commands {
		t.Run(strings.Join(command, " "), func(t *testing.T) {
			args := append(append([]string{}, command...), "--json", "--data-source", "live", "--size", "2")
			api.resetLog()
			var ids []string
			for page := 0; page < 2; page++ {
				rc, output, stderr := env.runRC(t, args...)
				if rc != 0 {
					t.Fatalf("page %d: exit %d: %s", page, rc, stderr)
				}
				var result struct {
					Results []struct{ ID string }
					Meta    struct {
						More     *bool `json:"has_more"`
						Next     *int  `json:"next_page"`
						Elements int   `json:"total_elements"`
						Pages    int   `json:"total_pages"`
					}
				}
				if err := json.Unmarshal([]byte(output), &result); err != nil {
					t.Fatal(err)
				}
				if result.Meta.More == nil || *result.Meta.More != (page == 0) || result.Meta.Elements != 3 || result.Meta.Pages != 2 {
					t.Fatalf("wrong page metadata: %s", output)
				}
				for _, row := range result.Results {
					ids = append(ids, row.ID)
				}
				if page == 0 {
					if result.Meta.Next == nil || *result.Meta.Next != 1 {
						t.Fatalf("missing next page: %s", output)
					}
					args = append(args, "--page", strconv.Itoa(*result.Meta.Next))
				} else if result.Meta.Next != nil {
					t.Fatalf("unexpected terminal continuation: %s", output)
				}
			}
			api.mu.Lock()
			defer api.mu.Unlock()
			if len(api.reqs) != 2 || api.reqs[0].path != api.reqs[1].path || api.reqs[1].page != "1" {
				t.Fatalf("unexpected requests: %+v", api.reqs)
			}
			for _, req := range api.reqs {
				if req.size != "2" || (command[0] == "usage-summaries" && (req.path != usagePath || req.usageDate != date || req.productID != product)) {
					t.Fatalf("request lost arguments: %+v", req)
				}
			}
			want := lists[api.reqs[0].path]
			if len(ids) != len(want) || len(ids) != 3 {
				t.Fatalf("got IDs %v from %s", ids, api.reqs[0].path)
			}
			for i, raw := range want {
				var row struct{ ID string }
				if err := json.Unmarshal([]byte(raw), &row); err != nil || ids[i] != row.ID {
					t.Fatalf("row %d: got %q, expected %s", i, ids[i], raw)
				}
			}
		})
	}
}
