// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"td-synnex-pp-cli/internal/cliutil/testenv"
	"td-synnex-pp-cli/internal/ionpage"
	"td-synnex-pp-cli/internal/mcp/bound"
	"td-synnex-pp-cli/internal/platform"
	"testing"
)

func TestIONSubscriptionTotalOnlyRead(t *testing.T) {
	for _, tc := range []struct {
		name  string
		known bool
	}{{"reported total", true}, {"missing total", false}} {
		t.Run(tc.name, func(t *testing.T) {
			known := tc.known
			testenv.Isolate(t)
			var pages []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				q := r.URL.Query()
				if r.URL.Path != "/accounts/10505/subscriptions" || q.Get("pagination.limit") != "51" || q.Get("customerId") != "42" {
					t.Errorf("request %s", r.URL)
				}
				page := q.Get("pagination.offset")
				pages = append(pages, page)
				ids := []int{}
				switch page {
				case "", "0":
					for i := 0; i < 51; i++ {
						ids = append(ids, i)
					}
				case "51":
					ids = append(ids, 51)
				default:
					t.Errorf("unexpected page %q", page)
				}
				body := map[string]any{"items": ids, "totalCount": "900"}
				if known {
					body["paginationResponse"] = map[string]int{"totalSize": 52}
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer srv.Close()
			t.Setenv("TD_SYNNEX_BASE_URL", srv.URL)
			t.Setenv("TD_SYNNEX_ACCESS_TOKEN", "fixture-token")
			t.Setenv("TD_SYNNEX_ACCOUNT_ID", "10505")
			endpoint := server.NewMCPServer("fixture", "test")
			RegisterTools(endpoint)
			type result struct {
				Truncated bool   `json:"truncated"`
				Rows      []int  `json:"items"`
				More      bool   `json:"has_more"`
				Next      string `json:"next_cursor"`
			}
			read := func(params map[string]any, wantError bool) result {
				t.Helper()
				params["accountId"] = 10505
				response := callTool(t, endpoint, "subscriptions_list", params)
				text := resultText(response)
				if response.IsError != wantError {
					t.Fatalf("error=%v: %s", response.IsError, text)
				}
				var r result
				if !wantError && json.Unmarshal([]byte(text), &r) != nil {
					t.Fatal(text)
				}
				return r
			}
			first := read(map[string]any{"pagination.limit": 51, "customerId": "42"}, false)
			if !first.Truncated {
				t.Fatalf("incorrect output truncation on first slice: %+v", first)
			}
			if !first.More || first.Next == "" || len(first.Rows) != 50 {
				t.Fatalf("first: %+v", first)
			}
			for i, row := range first.Rows {
				if row != i {
					t.Fatalf("first[%d]=%d", i, row)
				}
			}
			read(map[string]any{"cursor": first.Next, "customerId": "43"}, true)
			read(map[string]any{"cursor": first.Next, "customerId": "42", "pagination.limit": 99}, true)
			local := read(map[string]any{"cursor": first.Next, "customerId": "42"}, false)
			if local.Truncated {
				t.Fatalf("incorrect output truncation on local slice: %+v", local)
			}
			if !known {
				if len(local.Rows) != 1 || local.Rows[0] != 50 || local.More || local.Next != "" || len(pages) != 2 || pages[1] != "0" {
					t.Fatalf("last local slice with no vendor total: %+v", local)
				}
				return
			}
			if !local.More || local.Next == "" || len(local.Rows) != 1 || local.Rows[0] != 50 {
				t.Fatalf("local: %+v", local)
			}
			last := read(map[string]any{"cursor": local.Next, "customerId": "42"}, false)
			if last.Truncated {
				t.Fatalf("incorrect output truncation on last slice: %+v", last)
			}
			if last.More || last.Next != "" || len(last.Rows) != 1 || last.Rows[0] != 51 || len(pages) != 3 || pages[1] != "0" || pages[2] != "51" {
				t.Fatalf("last: %+v, upstream pages %v", last, pages)
			}
		})
	}
}

// The first vendor page used to fit at 59,995 bytes without platform metadata.
// Fitting the metadata afterward replaced the whole collection with a preview.
func TestSubscriptionMetadataBoundary(t *testing.T) {
	type row struct {
		ID    int    `json:"id"`
		Label string `json:"label"`
	}
	session := &platform.Session{ObservedIdentity: map[string]string{"tenant": "fixture"}, GateOutcome: platform.GateVerified}
	var cursor string
	seen := 0
	var starts []int
	for part := 0; part < 6; part++ {
		params := map[string]string{"pagination.limit": "51", "customerId": "42"}
		upstream, err := bound.UpstreamCursor(cursor)
		if err != nil {
			t.Fatal(err)
		}
		w, suffix, err := ionSubscriptionWindow("fixture", "identity", "/accounts/10505/subscriptions", params, nil, cursor, upstream)
		if err != nil {
			t.Fatal(err)
		}
		starts = append(starts, w.Start)
		rows := []row{}
		for id := w.Start; id < min(w.Start+w.Size, 52); id++ {
			n := 1600
			if id == 0 {
				n = 2777
			}
			rows = append(rows, row{id, strings.Repeat("A", n)})
		}
		data, err := json.Marshal(map[string]any{"items": rows, "paginationResponse": map[string]int{"totalSize": 52}, "totalCount": "900"})
		if err != nil {
			t.Fatal(err)
		}
		result := mcpToolPageResultTextWithPlatform("GET", data, mcpPageConfig{CursorParam: ionpage.Offset, window: w, suffix: suffix}, cursor, strconv.Itoa(w.Start), true, session)
		text := resultText(result)
		var page struct {
			Data struct {
				Items []row
				Next  string `json:"next_cursor"`
				More  bool   `json:"has_more"`
			}
			Meta json.RawMessage
		}
		if len(text) > bound.MaxBytes || json.Unmarshal([]byte(text), &page) != nil || len(page.Meta) == 0 || len(page.Data.Items) == 0 || page.Data.More != (page.Data.Next != "") {
			t.Fatalf("invalid page at %d: %d bytes", seen, len(text))
		}
		for _, row := range page.Data.Items {
			if row.ID != seen {
				t.Fatalf("got row %d, want %d", row.ID, seen)
			}
			seen++
		}
		cursor = page.Data.Next
		if cursor == "" {
			break
		}
	}
	if seen != 52 || len(starts) < 3 || starts[len(starts)-1] != 51 || cursor != "" {
		t.Fatalf("seen=%d starts=%v", seen, starts)
	}
}
