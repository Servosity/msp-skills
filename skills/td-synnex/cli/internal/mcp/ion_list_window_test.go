// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"github.com/mark3labs/mcp-go/server"
	"net/http"
	"net/http/httptest"
	"td-synnex-pp-cli/internal/cliutil/testenv"
	"testing"
)

func TestIONSubscriptionTotalOnlyRead(t *testing.T) {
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
		_ = json.NewEncoder(w).Encode(map[string]any{"items": ids, "paginationResponse": map[string]int{"totalSize": 52}, "totalCount": "900"})
	}))
	defer srv.Close()
	t.Setenv("TD_SYNNEX_BASE_URL", srv.URL)
	t.Setenv("TD_SYNNEX_ACCESS_TOKEN", "fixture-token")
	t.Setenv("TD_SYNNEX_ACCOUNT_ID", "10505")
	endpoint := server.NewMCPServer("fixture", "test")
	RegisterTools(endpoint)
	type result struct {
		Rows []int  `json:"items"`
		More bool   `json:"has_more"`
		Next string `json:"next_cursor"`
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
	if !first.More || first.Next == "" || len(first.Rows) != 50 {
		t.Fatalf("first: %+v", first)
	}
	read(map[string]any{"cursor": first.Next, "customerId": "43"}, true)
	read(map[string]any{"cursor": first.Next, "customerId": "42", "pagination.limit": 99}, true)
	local := read(map[string]any{"cursor": first.Next, "customerId": "42"}, false)
	if !local.More || local.Next == "" || len(local.Rows) != 1 || local.Rows[0] != 50 {
		t.Fatalf("local: %+v", local)
	}
	last := read(map[string]any{"cursor": local.Next, "customerId": "42"}, false)
	if last.More || last.Next != "" || len(last.Rows) != 1 || last.Rows[0] != 51 || len(pages) != 3 || pages[1] != "0" || pages[2] != "51" {
		t.Fatalf("last: %+v, upstream pages %v", last, pages)
	}
}
