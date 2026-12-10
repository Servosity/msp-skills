// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"slices"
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
		rows  int
	}{{"reported total", true, 52}, {"short last page without total", false, 52}, {"full last page without total", false, 102}} {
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
				start := 0
				if page != "" {
					n, err := strconv.Atoi(page)
					if err != nil || n < 0 || n > tc.rows {
						t.Errorf("unexpected page %q", page)
						return
					}
					start = n
				}
				for i := start; i < min(tc.rows, start+51); i++ {
					ids = append(ids, i)
				}
				body := map[string]any{"items": ids, "totalCount": "900"}
				if known {
					body["paginationResponse"] = map[string]int{"totalSize": tc.rows}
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
			if !local.More || local.Next == "" || len(local.Rows) != 1 || local.Rows[0] != 50 {
				t.Fatalf("local: %+v", local)
			}
			seen := 51
			cursor := local.Next
			for i := 0; i < 4; i++ {
				part := read(map[string]any{"cursor": cursor, "customerId": "42"}, false)
				for _, id := range part.Rows {
					if id != seen {
						t.Fatalf("got row %d want %d", id, seen)
					}
					seen++
				}
				if part.More != (part.Next != "") || part.Truncated != (len(part.Rows) == 50) {
					t.Fatalf("invalid slice %+v", part)
				}
				cursor = part.Next
				if !part.More {
					break
				}
			}
			want := []string{"", "0", "51"}
			if tc.rows == 102 {
				want = append(want, "51", "102")
			}
			if cursor != "" || seen != tc.rows || !slices.Equal(pages, want) {
				t.Fatalf("received %d, cursor %q, pages %v", seen, cursor, pages)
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

func TestRegisteredCustomerVendorTokenBoundary(t *testing.T) {
	for _, terminal := range []string{"omitted", "null"} {
		t.Run(terminal, func(t *testing.T) {
			testenv.Isolate(t)
			const token = "0002+next/="
			var tokens []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.Path != "/accounts/10505/customers" || q.Get("pageSize") != "51" || q.Get("filter.customerName") != "Acme" {
					t.Errorf("unexpected request %s", r.URL)
				}
				native := q.Get("pageToken")
				tokens = append(tokens, native)
				body := map[string]any{"region": "fixture"}
				rows := []int{}
				switch native {
				case "":
					for id := 0; id < 51; id++ {
						rows = append(rows, id)
					}
					body["nextPageToken"] = token
				case token:
					for id := 51; id < 102; id++ {
						rows = append(rows, id)
					}
					if terminal == "null" {
						body["nextPageToken"] = nil
					}
				default:
					t.Errorf("unexpected upstream cursor %q", native)
				}
				body["customers"] = rows
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer srv.Close()
			t.Setenv("TD_SYNNEX_BASE_URL", srv.URL)
			t.Setenv("TD_SYNNEX_ACCESS_TOKEN", "fixture-token")
			t.Setenv("TD_SYNNEX_ACCOUNT_ID", "10505")
			s := server.NewMCPServer("fixture", "test")
			RegisterTools(s)
			cursor := ""
			seen := 0
			for step, want := range []int{50, 1, 50, 1} {
				args := map[string]any{"accountId": 10505, "pageSize": 51, "filter.customerName": "Acme"}
				if cursor != "" {
					args["cursor"] = cursor
				}
				res := callTool(t, s, "customers_list", args)
				var page struct {
					Customers []int
					Region    string
					Native    json.RawMessage `json:"nextPageToken"`
					Next      string          `json:"next_cursor"`
					More      *bool           `json:"has_more"`
					Truncated bool            `json:"truncated"`
				}
				text := resultText(res)
				if res.IsError || json.Unmarshal([]byte(text), &page) != nil || page.Region != "fixture" || len(page.Customers) != want || page.More == nil || *page.More != (step < 3) || page.Truncated != (step == 0 || step == 2) {
					t.Fatalf("slice %d: %s", step, text)
				}
				wantNative := ""
				if step == 1 {
					wantNative = strconv.Quote(token)
				}
				if step >= 2 && terminal == "null" {
					wantNative = "null"
				}
				if string(page.Native) != wantNative {
					t.Fatalf("slice %d: native token %q, want %q", step, page.Native, wantNative)
				}
				for _, id := range page.Customers {
					if id != seen {
						t.Fatalf("customer %d, want %d", id, seen)
					}
					seen++
				}
				cursor = page.Next
				if (cursor != "") != *page.More || cursor == token {
					t.Fatalf("invalid opaque continuation in slice %d", step)
				}
				if !*page.More {
					break
				}
			}
			if seen != 102 || !slices.Equal(tokens, []string{"", "", token, token}) {
				t.Fatalf("seen %d, vendor cursors %q", seen, tokens)
			}
		})
	}
}
